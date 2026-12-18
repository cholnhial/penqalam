package auth

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/cholnhial/penqalam/internal/httpx"
)

type userJSON struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
}

func toJSON(u *User) userJSON { return userJSON{Email: u.Email, EmailVerified: u.EmailVerified} }

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// guard protects the auth endpoints that change state (see httpx.Guard).
func (s *Service) guard(next http.HandlerFunc) http.HandlerFunc { return httpx.Guard(s.origin, next) }

// limit applies a per-IP rate limit; it writes a 429 and returns false when exceeded.
func (s *Service) limit(w http.ResponseWriter, r *http.Request, name string, every time.Duration, burst int) bool {
	if s.limits.Allow(name+"|"+httpx.ClientIP(r), every, burst, s.now()) {
		return true
	}
	httpx.TooMany(w)
	return false
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !httpx.Decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	}
	if msg := passwordProblem(in.Password); msg != "" {
		httpx.Error(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	// Limit after validation, so typos don't use up the allowance.
	if !s.limit(w, r, "register", 12*time.Minute, 5) {
		return
	}
	hash, err := s.hasher.hash(in.Password)
	if err != nil {
		httpx.Internal(w, "auth: hash password", err)
		return
	}
	u, err := s.store.createUser(r.Context(), email, hash, s.now())
	if errors.Is(err, errEmailTaken) {
		httpx.Error(w, http.StatusConflict, "email_taken", "An account with this email already exists. Log in or reset your password.")
		return
	}
	if err != nil {
		httpx.Internal(w, "auth: create user", err)
		return
	}
	s.sendLink(r.Context(), u, purposeVerify)
	httpx.JSON(w, http.StatusCreated, map[string]any{"user": toJSON(u)})
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "login", 6*time.Second, 10) {
		return
	}
	var in credentials
	if !httpx.Decode(w, r, &in) {
		return
	}
	email, _ := normalizeEmail(in.Email)
	u, err := s.store.userByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, errNotFound) {
		httpx.Internal(w, "auth: find user", err)
		return
	}
	stored := s.hasher.dummy
	if u != nil {
		stored = u.PasswordHash
	}
	match, err := s.hasher.verify(in.Password, stored)
	if err != nil {
		httpx.Internal(w, "auth: verify password", err)
		return
	}
	if u == nil || !match {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "That email and password don't match.")
		return
	}
	if !u.EmailVerified {
		httpx.Error(w, http.StatusForbidden, "email_unverified", "Your email isn't confirmed yet. Open the link we sent you, or send a new one.")
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		httpx.Internal(w, "auth: start session", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
}

func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		if err := s.store.deleteSession(r.Context(), hashToken(c.Value)); err != nil {
			log.Printf("auth: delete session: %v", err)
		}
	}
	s.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteAccount erases the signed-in reader's account and everything in it (sessions,
// books, highlights, settings with the sealed key: all cascade from users). The reader types
// their email to confirm.
func (s *Service) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "delete", 2*time.Second, 5) {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	u := UserFrom(r.Context())
	if email, ok := normalizeEmail(in.Email); !ok || email != u.Email {
		httpx.Error(w, http.StatusBadRequest, "email_mismatch", "That isn't the email on this account.")
		return
	}
	if err := s.store.deleteUser(r.Context(), u.ID); err != nil {
		httpx.Internal(w, "auth: delete account", err)
		return
	}
	log.Printf("auth: account %d deleted", u.ID)
	s.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toJSON(UserFrom(r.Context()))})
}

func (s *Service) handleVerify(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "token", 2*time.Second, 30) {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	now := s.now()
	u, err := s.store.consumeEmailToken(r.Context(), purposeVerify, hashToken(in.Token), now,
		func(tx *sql.Tx, userID int64) error { return markVerified(r.Context(), tx, userID, now) })
	if errors.Is(err, errInvalidToken) {
		httpx.Error(w, http.StatusBadRequest, "invalid_token", "This link has expired or was already used.")
		return
	}
	if err != nil {
		httpx.Internal(w, "auth: verify email", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
}

// handleResend and handleForgot always answer 202, so they don't reveal which emails have
// accounts.
func (s *Service) handleResend(w http.ResponseWriter, r *http.Request) {
	s.emailLink(w, r, purposeVerify)
}

func (s *Service) handleForgot(w http.ResponseWriter, r *http.Request) {
	s.emailLink(w, r, purposeReset)
}

func (s *Service) emailLink(w http.ResponseWriter, r *http.Request, purpose string) {
	if !s.limit(w, r, "email-"+purpose, 3*time.Minute, 5) {
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	}
	u, err := s.store.userByEmail(r.Context(), email)
	switch {
	case errors.Is(err, errNotFound):
	case err != nil:
		httpx.Internal(w, "auth: find user", err)
		return
	case purpose == purposeVerify && u.EmailVerified:
	default:
		s.sendLink(r.Context(), u, purpose)
	}
	httpx.JSON(w, http.StatusAccepted, map[string]any{})
}

func (s *Service) handleReset(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "token", 2*time.Second, 30) {
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if msg := passwordProblem(in.Password); msg != "" {
		httpx.Error(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	hash, err := s.hasher.hash(in.Password)
	if err != nil {
		httpx.Internal(w, "auth: hash password", err)
		return
	}
	now := s.now()
	ctx := r.Context()
	u, err := s.store.consumeEmailToken(ctx, purposeReset, hashToken(in.Token), now, func(tx *sql.Tx, userID int64) error {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
			return err
		}
		// The link proved the user reads this inbox.
		if err := markVerified(ctx, tx, userID, now); err != nil {
			return err
		}
		// Sign out everywhere: whoever knew the old password is locked out.
		_, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
		return err
	})
	if errors.Is(err, errInvalidToken) {
		httpx.Error(w, http.StatusBadRequest, "invalid_token", "This link has expired or was already used.")
		return
	}
	if err != nil {
		httpx.Internal(w, "auth: reset password", err)
		return
	}
	s.clearCookie(w)
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
}
