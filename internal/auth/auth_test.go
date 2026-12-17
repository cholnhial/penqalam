package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/mail"
)

// --- test harness ---

type sentMail struct {
	to, template string
	data         mail.LinkData
}

type captureMailer struct {
	mu   sync.Mutex
	sent []sentMail
}

func (m *captureMailer) Send(_ context.Context, to, name string, data any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMail{to: to, template: name, data: data.(mail.LinkData)})
	return nil
}

func (m *captureMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

// lastToken returns the token from the most recent email of the given template.
func (m *captureMailer) lastToken(t *testing.T, template string) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(m.sent) - 1; i >= 0; i-- {
		if m.sent[i].template == template {
			u, err := url.Parse(m.sent[i].data.URL)
			if err != nil {
				t.Fatal(err)
			}
			return u.Query().Get("token")
		}
	}
	t.Fatalf("no %s email sent", template)
	return ""
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type harness struct {
	t     *testing.T
	h     http.Handler
	svc   *Service
	mail  *captureMailer
	clock *clock
}

var cheap = PasswordParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

func newHarness(t *testing.T) *harness {
	t.Helper()
	d, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	c := &clock{t: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	m := &captureMailer{}
	svc, err := New(d, m, Config{BaseURL: "https://penqalam.com", Password: cheap, Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.Routes(mux)
	return &harness{t: t, h: mux, svc: svc, mail: m, clock: c}
}

type resp struct {
	code   int
	body   map[string]any
	cookie *http.Cookie
}

func (r resp) errCode() string { s, _ := r.body["error"].(string); return s }

func (h *harness) do(method, path string, body any, cookie *http.Cookie, headers ...string) resp {
	h.t.Helper()
	var rdr *strings.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = strings.NewReader(string(b))
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	req.RemoteAddr = "198.51.100.7:4000"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)

	out := resp{code: rec.Code, body: map[string]any{}}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName {
			out.cookie = c
		}
	}
	return out
}

func creds(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}

func expect(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.code != code || r.errCode() != errCode {
		t.Fatalf("got %d %q (%v), want %d %q", r.code, r.errCode(), r.body, code, errCode)
	}
}

// --- tests ---

func TestRegisterConfirmLoginLogout(t *testing.T) {
	h := newHarness(t)

	r := h.do("POST", "/api/auth/register", creds(" Reader@Example.com ", "correct horse"), nil)
	expect(t, r, http.StatusCreated, "")
	if r.cookie != nil {
		t.Fatal("registering must not sign in")
	}
	if h.mail.count() != 1 || h.mail.sent[0].to != "reader@example.com" || h.mail.sent[0].template != mail.VerifyEmail {
		t.Fatalf("sent = %+v", h.mail.sent)
	}
	if !strings.HasPrefix(h.mail.sent[0].data.URL, "https://penqalam.com/verify?token=") {
		t.Fatalf("link = %s", h.mail.sent[0].data.URL)
	}

	expect(t, h.do("POST", "/api/auth/register", creds("READER@example.com", "another one"), nil), http.StatusConflict, "email_taken")

	// Right password, unconfirmed email: blocked, no session.
	r = h.do("POST", "/api/auth/login", creds("reader@example.com", "correct horse"), nil)
	expect(t, r, http.StatusForbidden, "email_unverified")
	if r.cookie != nil {
		t.Fatal("unconfirmed login must not set a session")
	}
	// Wrong password never reveals the unconfirmed state.
	expect(t, h.do("POST", "/api/auth/login", creds("reader@example.com", "wrong password"), nil), http.StatusUnauthorized, "invalid_credentials")

	// Resend within a minute is accepted but sends nothing; after a minute it sends a new
	// link and the old one stops working.
	first := h.mail.lastToken(t, mail.VerifyEmail)
	expect(t, h.do("POST", "/api/auth/resend-verification", map[string]string{"email": "reader@example.com"}, nil), http.StatusAccepted, "")
	if h.mail.count() != 1 {
		t.Fatal("resend inside the cooldown should not send")
	}
	h.clock.advance(61 * time.Second)
	expect(t, h.do("POST", "/api/auth/resend-verification", map[string]string{"email": "reader@example.com"}, nil), http.StatusAccepted, "")
	second := h.mail.lastToken(t, mail.VerifyEmail)
	if second == first {
		t.Fatal("resend should issue a new token")
	}
	expect(t, h.do("POST", "/api/auth/verify", map[string]string{"token": first}, nil), http.StatusBadRequest, "invalid_token")

	r = h.do("POST", "/api/auth/verify", map[string]string{"token": second}, nil)
	expect(t, r, http.StatusOK, "")
	if r.cookie != nil {
		t.Fatal("confirming must not sign in")
	}
	expect(t, h.do("POST", "/api/auth/verify", map[string]string{"token": second}, nil), http.StatusBadRequest, "invalid_token")

	// Resend for a confirmed address sends nothing.
	h.clock.advance(61 * time.Second)
	before := h.mail.count()
	h.do("POST", "/api/auth/resend-verification", map[string]string{"email": "reader@example.com"}, nil)
	if h.mail.count() != before {
		t.Fatal("no confirmation email for a confirmed address")
	}

	r = h.do("POST", "/api/auth/login", creds("READER@example.com", "correct horse"), nil)
	expect(t, r, http.StatusOK, "")
	session := r.cookie
	if session == nil || !session.HttpOnly || !session.Secure || session.SameSite != http.SameSiteLaxMode || session.Path != "/" {
		t.Fatalf("cookie = %+v", session)
	}

	r = h.do("GET", "/api/auth/me", nil, session)
	expect(t, r, http.StatusOK, "")
	user := r.body["user"].(map[string]any)
	if user["email"] != "reader@example.com" || user["emailVerified"] != true {
		t.Fatalf("me = %v", r.body)
	}

	r = h.do("POST", "/api/auth/logout", nil, session)
	if r.code != http.StatusNoContent || r.cookie == nil || r.cookie.MaxAge >= 0 {
		t.Fatalf("logout = %d, cookie %+v", r.code, r.cookie)
	}
	expect(t, h.do("GET", "/api/auth/me", nil, session), http.StatusUnauthorized, "unauthenticated")
}

func TestUnknownEmailLooksLikeWrongPassword(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("POST", "/api/auth/login", creds("nobody@example.com", "whatever1"), nil), http.StatusUnauthorized, "invalid_credentials")
	expect(t, h.do("POST", "/api/auth/forgot-password", map[string]string{"email": "nobody@example.com"}, nil), http.StatusAccepted, "")
	expect(t, h.do("POST", "/api/auth/resend-verification", map[string]string{"email": "nobody@example.com"}, nil), http.StatusAccepted, "")
	if h.mail.count() != 0 {
		t.Fatal("no email for unknown addresses")
	}
}

func registerConfirmed(t *testing.T, h *harness, email, password string) {
	t.Helper()
	expect(t, h.do("POST", "/api/auth/register", creds(email, password), nil), http.StatusCreated, "")
	expect(t, h.do("POST", "/api/auth/verify", map[string]string{"token": h.mail.lastToken(t, mail.VerifyEmail)}, nil), http.StatusOK, "")
}

func TestPasswordReset(t *testing.T) {
	h := newHarness(t)
	registerConfirmed(t, h, "reader@example.com", "old password")

	r := h.do("POST", "/api/auth/login", creds("reader@example.com", "old password"), nil)
	expect(t, r, http.StatusOK, "")
	oldSession := r.cookie

	expect(t, h.do("POST", "/api/auth/forgot-password", map[string]string{"email": "reader@example.com"}, nil), http.StatusAccepted, "")
	token := h.mail.lastToken(t, mail.ResetPassword)
	if !strings.Contains(h.mail.sent[len(h.mail.sent)-1].data.URL, "/reset-password?token=") {
		t.Fatalf("link = %s", h.mail.sent[len(h.mail.sent)-1].data.URL)
	}

	expect(t, h.do("POST", "/api/auth/reset-password", map[string]string{"token": token, "password": "short"}, nil), http.StatusBadRequest, "weak_password")
	expect(t, h.do("POST", "/api/auth/reset-password", map[string]string{"token": token, "password": "new password"}, nil), http.StatusOK, "")
	expect(t, h.do("POST", "/api/auth/reset-password", map[string]string{"token": token, "password": "new password"}, nil), http.StatusBadRequest, "invalid_token")

	expect(t, h.do("GET", "/api/auth/me", nil, oldSession), http.StatusUnauthorized, "unauthenticated")
	expect(t, h.do("POST", "/api/auth/login", creds("reader@example.com", "old password"), nil), http.StatusUnauthorized, "invalid_credentials")
	expect(t, h.do("POST", "/api/auth/login", creds("reader@example.com", "new password"), nil), http.StatusOK, "")
}

func TestResetConfirmsEmail(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("POST", "/api/auth/register", creds("reader@example.com", "old password"), nil), http.StatusCreated, "")
	expect(t, h.do("POST", "/api/auth/forgot-password", map[string]string{"email": "reader@example.com"}, nil), http.StatusAccepted, "")
	expect(t, h.do("POST", "/api/auth/reset-password", map[string]string{"token": h.mail.lastToken(t, mail.ResetPassword), "password": "new password"}, nil), http.StatusOK, "")
	expect(t, h.do("POST", "/api/auth/login", creds("reader@example.com", "new password"), nil), http.StatusOK, "")
}

func TestTokensExpire(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("POST", "/api/auth/register", creds("reader@example.com", "a password"), nil), http.StatusCreated, "")
	h.clock.advance(verifyLifetime + time.Second)
	expect(t, h.do("POST", "/api/auth/verify", map[string]string{"token": h.mail.lastToken(t, mail.VerifyEmail)}, nil), http.StatusBadRequest, "invalid_token")

	expect(t, h.do("POST", "/api/auth/forgot-password", map[string]string{"email": "reader@example.com"}, nil), http.StatusAccepted, "")
	h.clock.advance(resetLifetime + time.Second)
	expect(t, h.do("POST", "/api/auth/reset-password", map[string]string{"token": h.mail.lastToken(t, mail.ResetPassword), "password": "new password"}, nil), http.StatusBadRequest, "invalid_token")
}

func TestSessionExpiresAndRenews(t *testing.T) {
	h := newHarness(t)
	registerConfirmed(t, h, "reader@example.com", "a password")
	session := h.do("POST", "/api/auth/login", creds("reader@example.com", "a password"), nil).cookie

	h.clock.advance(10 * 24 * time.Hour) // 20 days left: no renewal
	if r := h.do("GET", "/api/auth/me", nil, session); r.code != http.StatusOK || r.cookie != nil {
		t.Fatalf("me = %d, renewed cookie %v", r.code, r.cookie)
	}
	h.clock.advance(10 * 24 * time.Hour) // 10 days left: renewed to 30
	if r := h.do("GET", "/api/auth/me", nil, session); r.code != http.StatusOK || r.cookie == nil {
		t.Fatalf("me = %d, want a renewed cookie", r.code)
	}
	h.clock.advance(29 * 24 * time.Hour)
	expect(t, h.do("GET", "/api/auth/me", nil, session), http.StatusOK, "")
	h.clock.advance(31 * 24 * time.Hour)
	expect(t, h.do("GET", "/api/auth/me", nil, session), http.StatusUnauthorized, "unauthenticated")

	// Cleanup removes it from the database too.
	if err := h.svc.store.deleteExpired(context.Background(), h.clock.now()); err != nil {
		t.Fatal(err)
	}
	var n int
	h.svc.store.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d sessions left after cleanup", n)
	}
}

func TestValidation(t *testing.T) {
	h := newHarness(t)
	for _, email := range []string{"", "reader", "reader@localhost", "Reader <r@example.com>", "a@b.", strings.Repeat("a", 250) + "@example.com"} {
		expect(t, h.do("POST", "/api/auth/register", creds(email, "a password"), nil), http.StatusBadRequest, "invalid_email")
	}
	expect(t, h.do("POST", "/api/auth/register", creds("reader@example.com", "1234567"), nil), http.StatusBadRequest, "weak_password")
	expect(t, h.do("POST", "/api/auth/register", creds("reader@example.com", strings.Repeat("x", 129)), nil), http.StatusBadRequest, "weak_password")
}

func TestWriteGuards(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil, "Origin", "https://evil.example"), http.StatusForbidden, "bad_origin")
	expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil, "Origin", "https://penqalam.com"), http.StatusUnauthorized, "invalid_credentials")
	expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil, "Content-Type", "text/plain"), http.StatusUnsupportedMediaType, "bad_request")
	expect(t, h.do("POST", "/api/auth/login", map[string]string{"email": strings.Repeat("a", maxBody)}, nil), http.StatusBadRequest, "bad_request")
}

func TestLoginRateLimit(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 10; i++ {
		expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil), http.StatusUnauthorized, "invalid_credentials")
	}
	expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil), http.StatusTooManyRequests, "too_many_requests")
	h.clock.advance(time.Minute)
	expect(t, h.do("POST", "/api/auth/login", creds("a@example.com", "a password"), nil), http.StatusUnauthorized, "invalid_credentials")
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Real-IP", "203.0.113.9")
	if got := clientIP(r); got != "203.0.113.9" {
		t.Errorf("behind nginx: %s", got)
	}
	r.RemoteAddr = "198.51.100.7:5000" // not loopback: the header is ignored
	if got := clientIP(r); got != "198.51.100.7" {
		t.Errorf("direct: %s", got)
	}
}

func TestPasswordHashing(t *testing.T) {
	h, err := newHasher(cheap, 1)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := h.hash("päss wörd")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(enc, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Fatalf("hash = %s", enc)
	}
	if ok, err := h.verify("päss wörd", enc); !ok || err != nil {
		t.Fatalf("verify = %v, %v", ok, err)
	}
	if ok, _ := h.verify("pass word", enc); ok {
		t.Fatal("wrong password verified")
	}
	if again, _ := h.hash("päss wörd"); again == enc {
		t.Fatal("salt should make every hash different")
	}
	// A hasher with other params still checks old hashes: params come from the hash.
	other, _ := newHasher(PasswordParams{Memory: 128, Time: 2, Threads: 1, SaltLen: 16, KeyLen: 32}, 1)
	if ok, _ := other.verify("päss wörd", enc); !ok {
		t.Fatal("params should be read from the stored hash")
	}
	for _, bad := range []string{"", "$argon2i$v=19$m=64,t=1,p=1$c2FsdA$aGFzaA", "$argon2id$v=19$m=x$a$b"} {
		if _, err := h.verify("x", bad); err == nil {
			t.Errorf("malformed hash %q accepted", bad)
		}
	}
}

func TestRegisterRateLimit(t *testing.T) {
	h := newHarness(t)
	for i := 0; i < 5; i++ {
		expect(t, h.do("POST", "/api/auth/register", creds(string(rune('a'+i))+"@example.com", "a password"), nil), http.StatusCreated, "")
	}
	expect(t, h.do("POST", "/api/auth/register", creds("f@example.com", "a password"), nil), http.StatusTooManyRequests, "too_many_requests")
}
