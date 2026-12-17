package auth

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"time"
)

const maxBody = 16 << 10

type userJSON struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
}

func toJSON(u *User) userJSON { return userJSON{Email: u.Email, EmailVerified: u.EmailVerified} }

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// write guards state-changing endpoints: same-origin only, JSON only, small bodies.
func (s *Service) write(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != s.origin {
			writeError(w, http.StatusForbidden, "bad_origin", "This request came from another site.")
			return
		}
		if r.ContentLength != 0 {
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				writeError(w, http.StatusUnsupportedMediaType, "bad_request", "Send JSON.")
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		next(w, r)
	}
}

// limit applies a per-IP rate limit; it writes a 429 and returns false when exceeded.
func (s *Service) limit(w http.ResponseWriter, r *http.Request, name string, every time.Duration, burst int) bool {
	if s.limits.allow(name+"|"+clientIP(r), every, burst, s.now()) {
		return true
	}
	writeError(w, http.StatusTooManyRequests, "too_many_requests", "Too many attempts. Wait a few minutes and try again.")
	return false
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The request could not be read.")
		return false
	}
	return true
}

func (s *Service) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	}
	if msg := passwordProblem(in.Password); msg != "" {
		writeError(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	// Limit after validation, so typos don't use up the allowance.
	if !s.limit(w, r, "register", 12*time.Minute, 5) {
		return
	}
	hash, err := s.hasher.hash(in.Password)
	if err != nil {
		internalError(w, "hash password", err)
		return
	}
	u, err := s.store.createUser(r.Context(), email, hash, s.now())
	if errors.Is(err, errEmailTaken) {
		writeError(w, http.StatusConflict, "email_taken", "An account with this email already exists. Log in or reset your password.")
		return
	}
	if err != nil {
		internalError(w, "create user", err)
		return
	}
	s.sendLink(r.Context(), u, purposeVerify)
	writeJSON(w, http.StatusCreated, map[string]any{"user": toJSON(u)})
}

func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "login", 6*time.Second, 10) {
		return
	}
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	email, _ := normalizeEmail(in.Email)
	u, err := s.store.userByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, errNotFound) {
		internalError(w, "find user", err)
		return
	}
	stored := s.hasher.dummy
	if u != nil {
		stored = u.PasswordHash
	}
	match, err := s.hasher.verify(in.Password, stored)
	if err != nil {
		internalError(w, "verify password", err)
		return
	}
	if u == nil || !match {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "That email and password don't match.")
		return
	}
	if !u.EmailVerified {
		writeError(w, http.StatusForbidden, "email_unverified", "Your email isn't confirmed yet. Open the link we sent you, or send a new one.")
		return
	}
	if err := s.startSession(w, r, u); err != nil {
		internalError(w, "start session", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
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

func (s *Service) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"user": toJSON(UserFrom(r.Context()))})
}

func (s *Service) handleVerify(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "token", 2*time.Second, 30) {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	now := s.now()
	u, err := s.store.consumeEmailToken(r.Context(), purposeVerify, hashToken(in.Token), now,
		func(tx *sql.Tx, userID int64) error { return markVerified(r.Context(), tx, userID, now) })
	if errors.Is(err, errInvalidToken) {
		writeError(w, http.StatusBadRequest, "invalid_token", "This link has expired or was already used.")
		return
	}
	if err != nil {
		internalError(w, "verify email", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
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
	if !decode(w, r, &in) {
		return
	}
	email, ok := normalizeEmail(in.Email)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_email", "Enter a valid email address.")
		return
	}
	u, err := s.store.userByEmail(r.Context(), email)
	switch {
	case errors.Is(err, errNotFound):
	case err != nil:
		internalError(w, "find user", err)
		return
	case purpose == purposeVerify && u.EmailVerified:
	default:
		s.sendLink(r.Context(), u, purpose)
	}
	writeJSON(w, http.StatusAccepted, map[string]any{})
}

func (s *Service) handleReset(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "token", 2*time.Second, 30) {
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if msg := passwordProblem(in.Password); msg != "" {
		writeError(w, http.StatusBadRequest, "weak_password", msg)
		return
	}
	hash, err := s.hasher.hash(in.Password)
	if err != nil {
		internalError(w, "hash password", err)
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
		writeError(w, http.StatusBadRequest, "invalid_token", "This link has expired or was already used.")
		return
	}
	if err != nil {
		internalError(w, "reset password", err)
		return
	}
	s.clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"user": toJSON(u)})
}

// --- responses ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

func internalError(w http.ResponseWriter, what string, err error) {
	log.Printf("auth: %s: %v", what, err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Try again in a moment.")
}
