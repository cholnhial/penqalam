// Package auth handles accounts: registration, email confirmation, login sessions and
// password resets.
package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cholnhial/penqalam/internal/httpx"
	"github.com/cholnhial/penqalam/internal/mail"
)

const (
	cookieName      = "penqalam_session"
	sessionLifetime = 30 * 24 * time.Hour
	sessionRenewAt  = 15 * 24 * time.Hour // extend sessions with less than this left
	verifyLifetime  = 24 * time.Hour
	resetLifetime   = time.Hour
	emailCooldown   = time.Minute // one email per address per purpose per minute
	mailTimeout     = 20 * time.Second
)

// Mailer sends a named email template; *mail.Mailer implements it.
type Mailer interface {
	Send(ctx context.Context, to, name string, data any) error
}

// Config configures the Service.
type Config struct {
	// BaseURL is the public address (https://penqalam.com). It builds email links, is the only
	// Origin allowed on API writes, and makes the cookie Secure when it is https.
	BaseURL string
	// Password sets argon2id cost; zero means DefaultPasswordParams. Tests use cheap values.
	Password PasswordParams
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service is the auth API and session lookup.
type Service struct {
	store    store
	mail     Mailer
	hasher   *hasher
	base     string
	origin   string
	secure   bool
	now      func() time.Time
	limits   *httpx.Limiter
	cooldown *cooldown
}

// New creates the Service. db must already be migrated.
func New(db *sql.DB, mailer Mailer, cfg Config) (*Service, error) {
	u, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/"))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("auth: base URL %q must be absolute", cfg.BaseURL)
	}
	p := cfg.Password
	if p == (PasswordParams{}) {
		p = DefaultPasswordParams
	}
	h, err := newHasher(p, 2)
	if err != nil {
		return nil, err
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		store:    store{db: db},
		mail:     mailer,
		hasher:   h,
		base:     u.String(),
		origin:   u.Scheme + "://" + u.Host,
		secure:   u.Scheme == "https",
		now:      now,
		limits:   httpx.NewLimiter(),
		cooldown: newCooldown(),
	}, nil
}

// Origin is the scheme://host that API writes must come from.
func (s *Service) Origin() string { return s.origin }

// Routes registers the auth API on mux.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.guard(s.handleRegister))
	mux.HandleFunc("POST /api/auth/login", s.guard(s.handleLogin))
	mux.HandleFunc("POST /api/auth/logout", s.guard(s.handleLogout))
	mux.HandleFunc("GET /api/auth/me", s.RequireUser(s.handleMe))
	mux.HandleFunc("POST /api/auth/verify", s.guard(s.handleVerify))
	mux.HandleFunc("POST /api/auth/resend-verification", s.guard(s.handleResend))
	mux.HandleFunc("POST /api/auth/forgot-password", s.guard(s.handleForgot))
	mux.HandleFunc("POST /api/auth/reset-password", s.guard(s.handleReset))
	mux.HandleFunc("POST /api/auth/delete-account", s.guard(s.RequireUser(s.handleDeleteAccount)))
}

// RunCleanup deletes expired sessions and tokens and forgets idle rate limits, every interval,
// until ctx ends.
func (s *Service) RunCleanup(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			now := s.now()
			if err := s.store.deleteExpired(ctx, now); err != nil && ctx.Err() == nil {
				log.Printf("auth cleanup: %v", err)
			}
			s.limits.Prune(now.Add(-time.Hour))
			s.cooldown.prune(now.Add(-emailCooldown))
		}
	}
}

// --- sessions ---

type ctxKey struct{}

// UserFrom returns the signed-in user stored by RequireUser.
func UserFrom(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// RequireUser runs next only for a request with a live session (401 otherwise), with the user
// available through UserFrom. Sessions with under 15 days left are extended to 30.
func (s *Service) RequireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.authenticate(w, r)
		if err != nil {
			if !errors.Is(err, errNotFound) {
				log.Printf("auth: session lookup: %v", err)
			}
			httpx.Error(w, http.StatusUnauthorized, "unauthenticated", "Please log in.")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	}
}

// SignedIn reports whether r carries a live session (and renews it, as any request does).
func (s *Service) SignedIn(w http.ResponseWriter, r *http.Request) bool {
	_, err := s.authenticate(w, r)
	return err == nil
}

func (s *Service) authenticate(w http.ResponseWriter, r *http.Request) (*User, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, errNotFound
	}
	hash := hashToken(c.Value)
	now := s.now()
	u, expires, err := s.store.sessionUser(r.Context(), hash, now)
	if err != nil {
		return nil, err
	}
	if expires.Sub(now) < sessionRenewAt {
		newExpiry := now.Add(sessionLifetime)
		if err := s.store.extendSession(r.Context(), hash, newExpiry); err == nil {
			s.setCookie(w, c.Value, newExpiry)
		}
	}
	return u, nil
}

func (s *Service) startSession(w http.ResponseWriter, r *http.Request, u *User) error {
	token, hash, err := newToken()
	if err != nil {
		return err
	}
	now := s.now()
	expires := now.Add(sessionLifetime)
	ua := r.UserAgent()
	if len(ua) > 200 {
		ua = ua[:200]
	}
	if err := s.store.createSession(r.Context(), u.ID, hash, ua, now, expires); err != nil {
		return err
	}
	s.setCookie(w, token, expires)
	return nil
}

func (s *Service) setCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   s.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}

// --- email links ---

// sendLink issues a fresh token for purpose and emails the link, unless an email for the same
// address and purpose went out in the last minute. Send failures are logged, not returned:
// the user can always ask for another link.
func (s *Service) sendLink(ctx context.Context, u *User, purpose string) {
	now := s.now()
	if !s.cooldown.allow(purpose+"|"+u.Email, emailCooldown, now) {
		return
	}
	lifetime, path, template, expiresIn := verifyLifetime, "/verify", mail.VerifyEmail, "24 hours"
	if purpose == purposeReset {
		lifetime, path, template, expiresIn = resetLifetime, "/reset-password", mail.ResetPassword, "1 hour"
	}
	token, hash, err := newToken()
	if err != nil {
		log.Printf("auth: token: %v", err)
		return
	}
	if err := s.store.createEmailToken(ctx, u.ID, purpose, hash, now, now.Add(lifetime)); err != nil {
		log.Printf("auth: save %s token: %v", purpose, err)
		return
	}
	// Finish sending even if the browser goes away mid-request.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailTimeout)
	defer cancel()
	link := s.base + path + "?token=" + token
	if err := s.mail.Send(ctx, u.Email, template, mail.LinkData{URL: link, ExpiresIn: expiresIn}); err != nil {
		log.Printf("auth: send %s email to %s: %v", purpose, u.Email, err)
	}
}
