// Package review helps readers remember what they highlighted. For the books a reader puts in
// review, the AI picks the ideas worth recalling and asks about them; the reader answers in their
// own words, the AI marks the answer against the passage, and the idea comes back when it starts
// to fade. Marks are kept; answers never are, and neither they nor the passages are logged.
package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// Asker puts a question to the AI on someone's credit. *settings.Service is one.
type Asker interface {
	Ask(ctx context.Context, userID int64, q decode.Question) (*decode.Answer, error)
}

type Service struct {
	store  store
	auth   *auth.Service
	ai     Asker
	limits *httpx.Limiter
	now    func() time.Time

	reminders Reminders
	fullDay   string // when the day's reminders last ran out, to log it once; the loop's own

	base context.Context // background work stops when it ends
	jobs sync.WaitGroup
	mu   sync.Mutex
	busy map[int64]bool      // readers whose ideas are being prepared
	next map[int64]bool      // of them, those who added a book meanwhile
	fail map[int64]time.Time // when preparing last failed, so it isn't tried at every look
	pace map[int64]pace      // how each reader's preparing is going

	practice map[int64]practiceDay // practice answers the AI marked today
}

// New returns the service. Ideas are prepared in the background until ctx ends.
func New(ctx context.Context, db *sql.DB, authSvc *auth.Service, ai Asker) *Service {
	return &Service{store: store{db: db}, auth: authSvc, ai: ai, limits: httpx.NewLimiter(), now: time.Now,
		base: ctx, busy: map[int64]bool{}, next: map[int64]bool{}, fail: map[int64]time.Time{}, pace: map[int64]pace{}, practice: map[int64]practiceDay{}}
}

func (s *Service) Routes(mux *http.ServeMux) {
	user := s.auth.RequireUser
	write := func(h http.HandlerFunc) http.HandlerFunc {
		return httpx.Guard(s.auth.Origin(), user(func(w http.ResponseWriter, r *http.Request) {
			if !s.limits.Allow(fmt.Sprintf("review|%d", auth.UserFrom(r.Context()).ID), time.Second, 60, s.now()) {
				httpx.TooMany(w)
				return
			}
			h(w, r)
		}))
	}
	mux.HandleFunc("GET /api/review", user(s.handleGet))
	mux.HandleFunc("GET /api/review/books", user(s.handleShelf))
	mux.HandleFunc("PUT /api/review/books", write(s.handleBooks))
	mux.HandleFunc("GET /api/review/books/{id}/stopped", user(s.handleStopped))
	mux.HandleFunc("GET /api/review/books/{id}/session", user(s.handleBookSession))
	mux.HandleFunc("POST /api/review/questions/{id}/practice", write(s.handlePractice))
	mux.HandleFunc("GET /api/review/settings", user(s.handleGetSettings))
	mux.HandleFunc("PUT /api/review/settings", write(s.handleSettings))
	mux.HandleFunc("GET /api/review/unsubscribe", s.handleUnsubscribeLink)
	mux.HandleFunc("POST /api/review/unsubscribe", s.handleUnsubscribe)
	mux.HandleFunc("GET /api/review/session", user(s.handleSession))
	mux.HandleFunc("POST /api/review/questions/{id}/answer", write(s.handleAnswer))
	mux.HandleFunc("POST /api/review/questions/{id}/mark", write(s.handleMark))
	mux.HandleFunc("POST /api/review/questions/{id}/retry", write(s.handleRetry))
	mux.HandleFunc("POST /api/review/questions/{id}/reject", write(s.handleReject))
	mux.HandleFunc("PATCH /api/review/ideas/{id}", write(s.handleIdea))
}

// RunCleanup forgets idle rate-limit buckets and old failures until ctx ends.
func (s *Service) RunCleanup(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.limits.Prune(s.now().Add(-time.Hour))
			s.mu.Lock()
			for id, at := range s.fail {
				if s.now().Sub(at) > failurePause {
					delete(s.fail, id)
				}
			}
			s.mu.Unlock()
		}
	}
}

func notFound(w http.ResponseWriter) {
	httpx.Error(w, http.StatusNotFound, "not_found", "This isn't in your review.")
}

func invalid(w http.ResponseWriter, message string) {
	httpx.Error(w, http.StatusBadRequest, "invalid", message)
}

func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64) // 0 belongs to nobody
	return id
}

type overview struct {
	Started   bool    `json:"started"`
	BookIDs   []int64 `json:"bookIds"`
	Ready     int     `json:"ready"` // questions in today's session now
	Retry     int     `json:"retry"` // missed today, to try once more
	DoneToday int     `json:"doneToday"`
	Preparing bool    `json:"preparing"`
	Failed    bool    `json:"failed"` // ideas couldn't be prepared a moment ago
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	s.prepareIfNeeded(r.Context(), u.ID)
	s.writeOverview(w, r, u.ID)
}

func (s *Service) writeOverview(w http.ResponseWriter, r *http.Request, userID int64) {
	books, err := s.store.books(r.Context(), userID)
	if err != nil {
		httpx.Internal(w, "review: books", err)
		return
	}
	preparing := s.preparing(userID) // before looking, so ideas ready since aren't missed
	today, err := s.today(r.Context(), userID, false, s.now())
	if err != nil {
		httpx.Internal(w, "review: today", err)
		return
	}
	httpx.JSON(w, http.StatusOK, overview{Started: len(books) > 0, BookIDs: books,
		Ready: len(today.Items), Retry: len(today.Retry), DoneToday: today.DoneToday, Preparing: preparing, Failed: s.failed(userID)})
}

func (s *Service) handleBooks(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		BookIDs []int64 `json:"bookIds"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if in.BookIDs == nil { // the whole list is replaced, so a missing one must not empty it
		invalid(w, "Choose the books to review.")
		return
	}
	added, err := s.store.setBooks(r.Context(), u.ID, in.BookIDs, s.now().Unix())
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return
	}
	if err != nil {
		httpx.Internal(w, "review: set books", err)
		return
	}
	if len(in.BookIDs) > 0 && !s.failed(u.ID) {
		s.prepareSoon(u.ID, added)
	}
	s.writeOverview(w, r, u.ID)
}

func (s *Service) handleIdea(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	var in struct {
		Dropped bool `json:"dropped"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	err := s.store.setDropped(r.Context(), u.ID, pathID(r), in.Dropped)
	switch {
	case errors.Is(err, errNotFound):
		notFound(w)
	case err != nil:
		httpx.Internal(w, "review: drop", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// readJSON reads the model's JSON, forgiving a code fence around it.
func readJSON(text string, v any) error {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		text = strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```")
		text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	}
	if json.Unmarshal([]byte(text), v) != nil {
		return errUnreadable // never the JSON error, which can quote the text
	}
	return nil
}

var errUnreadable = errors.New("review: unreadable answer")

// cut shortens text to at most n characters.
func cut(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}
