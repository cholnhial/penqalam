package kindle

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

func hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

func (s *Service) handleStatus(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	st, err := s.store.status(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "kindle: status", err)
		return
	}
	st.Enabled = s.enabled(u.Email)
	httpx.JSON(w, http.StatusOK, st)
}

// handleCode makes the one-time code the web app hands to the Kindle app.
func (s *Service) handleCode(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !s.enabled(u.Email) {
		off(w)
		return
	}
	if !s.limits.Allow(fmt.Sprintf("code|%d", u.ID), 30*time.Second, 20, s.now()) {
		httpx.TooMany(w)
		return
	}
	code := rand.Text()
	if err := s.store.addCode(r.Context(), u.ID, hash(code), s.now().Add(codeLifetime)); err != nil {
		httpx.Internal(w, "kindle: code", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"code": code})
}

// handleAgain makes the next sync read every book, including ones the reader deleted here.
func (s *Service) handleAgain(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	if !s.enabled(u.Email) {
		off(w)
		return
	}
	if err := s.store.forgetReads(r.Context(), u.ID); err != nil {
		httpx.Internal(w, "kindle: again", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleLink links the app's token to the code's account. It answers whose account it is: the app shows
// that and asks before importing, so a link from someone else can't quietly take a reader's notes.
func (s *Service) handleLink(w http.ResponseWriter, r *http.Request) {
	if !current(w, r) {
		return
	}
	if !s.limits.Allow("link|"+httpx.ClientIP(r), 10*time.Second, 20, s.now()) {
		httpx.TooMany(w)
		return
	}
	var in struct {
		Code  string `json:"code"`
		Token string `json:"token"` // made by the app, so asking again is safe
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if len(in.Token) < 40 || len(in.Token) > 200 {
		httpx.Error(w, http.StatusBadRequest, "invalid", "The app sent something unexpected. Update it and try again.")
		return
	}
	u, err := s.store.link(r.Context(), hash(in.Code), hash(in.Token), s.now())
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_code", "That link has expired. Open the app again from Penqalam's Settings.")
		return
	}
	if err != nil {
		httpx.Internal(w, "kindle: link", err)
		return
	}
	if !s.enabled(u.email) {
		off(w)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"email": u.email})
}

func (s *Service) handleMe(w http.ResponseWriter, _ *http.Request, u reader) {
	httpx.JSON(w, http.StatusOK, map[string]string{"email": u.email})
}

func (s *Service) handleUnlink(w http.ResponseWriter, r *http.Request) {
	s.unlink(w, r, auth.UserFrom(r.Context()).ID)
}

func (s *Service) handleAppUnlink(w http.ResponseWriter, r *http.Request, u reader) {
	s.unlink(w, r, u.id)
}

func (s *Service) unlink(w http.ResponseWriter, r *http.Request, userID int64) {
	if err := s.store.unlink(r.Context(), userID); err != nil {
		httpx.Internal(w, "kindle: unlink", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
