// Package kindle takes in the Kindle books, highlights and notes that the Penqalam Kindle app
// reads on a reader's own phone, covers included. The app is linked to an account with a one-time code and gets a
// token that can only import. Amazon sign-ins stay on the phone; nothing here talks to Amazon.
package kindle

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/catalog"
	"github.com/cholnhial/penqalam/internal/httpx"
)

const (
	MaxBatch = 500     // highlights in one request
	maxBody  = 1 << 20 // nginx allows 2 MB
	maxBooks = 5000    // books in one plan
	MaxText  = 20000   // longer passages are cut
	maxNote  = 5000
	maxCover = 300 << 10 // bytes of a cover image; the app sends about 100 KB

	codeLifetime = 5 * time.Minute
	// minAppVersion is the oldest app that still works with this server.
	minAppVersion = 1
)

// Filler looks up a book's cover and details; *books.Service is one.
type Filler interface {
	FillInfo(ctx context.Context, userID, bookID int64) error
}

type Service struct {
	store     store
	auth      *auth.Service
	fill      Filler
	users     string // who may import: "" nobody, "*" everyone, or emails separated by commas
	limits    *httpx.Limiter
	now       func() time.Time
	wake      chan struct{}
	fillEvery time.Duration
	fillPause time.Duration // before trying again the books the catalogs were unavailable for
}

func New(db *sql.DB, authSvc *auth.Service, fill Filler, users string) *Service {
	return &Service{store: store{db: db}, auth: authSvc, fill: fill, users: users, limits: httpx.NewLimiter(),
		now: time.Now, wake: make(chan struct{}, 1), fillEvery: 3 * time.Second, fillPause: 30 * time.Minute}
}

// Describe says who may import, for the startup log. It names nobody.
func (s *Service) Describe() string {
	switch strings.TrimSpace(s.users) {
	case "":
		return "off"
	case "*":
		return "everyone"
	}
	return fmt.Sprintf("%d listed", len(strings.Split(s.users, ",")))
}

func (s *Service) enabled(email string) bool {
	if strings.TrimSpace(s.users) == "*" {
		return true
	}
	for _, u := range strings.Split(s.users, ",") {
		if u = strings.TrimSpace(u); u != "" && strings.EqualFold(u, email) {
			return true
		}
	}
	return false
}

func (s *Service) Routes(mux *http.ServeMux) {
	// The web app, with the session cookie.
	user := s.auth.RequireUser
	mux.HandleFunc("GET /api/kindle", user(s.handleStatus))
	mux.HandleFunc("POST /api/kindle/code", httpx.Guard(s.auth.Origin(), user(s.handleCode)))
	mux.HandleFunc("POST /api/kindle/again", httpx.Guard(s.auth.Origin(), user(s.handleAgain)))
	mux.HandleFunc("DELETE /api/kindle/link", httpx.Guard(s.auth.Origin(), user(s.handleUnlink)))
	// The Kindle app, with its token.
	app := func(h func(http.ResponseWriter, *http.Request, reader)) http.HandlerFunc {
		return httpx.GuardLimit(s.auth.Origin(), maxBody, s.requireApp(h))
	}
	mux.HandleFunc("POST /api/kindle/app/link", httpx.Guard(s.auth.Origin(), s.handleLink))
	mux.HandleFunc("GET /api/kindle/app/me", app(s.handleMe))
	mux.HandleFunc("POST /api/kindle/app/plan", app(s.handlePlan))
	mux.HandleFunc("POST /api/kindle/app/books", app(s.handleBook))
	mux.HandleFunc("POST /api/kindle/app/covers", app(s.handleCover))
	mux.HandleFunc("POST /api/kindle/app/done", app(s.handleDone))
	// Unlinking works for an app that is too old or an account that lost access, too.
	mux.HandleFunc("DELETE /api/kindle/app/link", httpx.Guard(s.auth.Origin(), s.withToken(s.handleAppUnlink)))
}

// current refuses apps too old for this server.
func current(w http.ResponseWriter, r *http.Request) bool {
	if v := r.Header.Get("X-Kindle-App"); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < minAppVersion {
			httpx.Error(w, http.StatusUpgradeRequired, "update_required", "This version of the app is too old. Get the new one from Penqalam's Settings.")
			return false
		}
	}
	return true
}

func off(w http.ResponseWriter) {
	httpx.Error(w, http.StatusForbidden, "kindle_off", "Kindle import isn't available for this account yet.")
}

// requireApp lets a linked, current app of a reader who may import through.
func (s *Service) requireApp(next func(http.ResponseWriter, *http.Request, reader)) http.HandlerFunc {
	allowed := s.withToken(func(w http.ResponseWriter, r *http.Request, u reader) {
		if !s.enabled(u.email) {
			off(w)
			return
		}
		next(w, r, u)
	})
	return func(w http.ResponseWriter, r *http.Request) {
		if current(w, r) {
			allowed(w, r)
		}
	}
}

func (s *Service) withToken(next func(http.ResponseWriter, *http.Request, reader)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		var u reader
		err := errNotFound
		if ok && token != "" {
			u, err = s.store.readerByToken(r.Context(), hash(token))
		}
		if errors.Is(err, errNotFound) {
			httpx.Error(w, http.StatusUnauthorized, "not_linked", "This phone isn't linked any more. Open it again from Penqalam's Settings.")
			return
		}
		if err != nil {
			httpx.Internal(w, "kindle: token", err)
			return
		}
		// 5 requests a second on average: a bulk import sends a few per book.
		if !s.limits.Allow(fmt.Sprintf("app|%d", u.id), 200*time.Millisecond, 300, s.now()) {
			httpx.TooMany(w)
			return
		}
		next(w, r, u)
	}
}

// Run fills in the covers and details of newly imported books, a few at a time so a bulk import
// doesn't use up the catalogs, and tidies up, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	tidy := time.NewTicker(time.Hour)
	defer tidy.Stop()
	tried := map[int64]bool{}
	var later []int64 // the catalogs were unavailable: tried again once the others have had a turn
	for {
		wait := time.Duration(-1)
		u, id, err := s.store.nextToFill(ctx, tried, s.now().Add(-7*24*time.Hour))
		switch {
		case err == nil:
			wait = s.fillEvery
			c, cancel := context.WithTimeout(ctx, 30*time.Second)
			err = s.fill.FillInfo(c, u, id)
			cancel()
			if errors.Is(err, catalog.ErrUnavailable) {
				later = append(later, id)
			}
			tried[id] = true // found, or not in the catalogs: Refresh book info is still there
		case errors.Is(err, errNotFound) && len(later) > 0:
			for _, id := range later {
				delete(tried, id)
			}
			later, wait = nil, s.fillPause
		case !errors.Is(err, errNotFound) && ctx.Err() == nil:
			log.Printf("kindle: next book to look up: %v", err)
			wait = time.Minute
		}
		var next <-chan time.Time
		wake := s.wake
		if wait >= 0 {
			next, wake = time.After(wait), nil
		}
		select {
		case <-ctx.Done():
			return
		case <-next:
		case <-wake:
		case <-tidy.C:
			s.limits.Prune(s.now().Add(-time.Hour))
			if err := s.store.deleteExpiredCodes(ctx, s.now()); err != nil && ctx.Err() == nil {
				log.Printf("kindle cleanup: %v", err)
			}
		}
	}
}
