package review

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/books"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/highlights"
	"github.com/cholnhial/penqalam/internal/mail"
	"github.com/cholnhial/penqalam/internal/secret"
)

type mailbox struct{ last mail.LinkData }

func (m *mailbox) Send(_ context.Context, _, _ string, data any) error {
	m.last = data.(mail.LinkData)
	return nil
}

// fakeAI answers like the model: it keeps every passage unless its text says "fragment", and
// marks answers by the word they start with (right, half, wrong).
type fakeAI struct {
	mu     sync.Mutex
	asked  []decode.Question
	err    error
	reply  func(q decode.Question) string // instead of the usual answer
	refuse func(q decode.Question) error  // fails some questions
	hold   chan struct{}                  // when set, answers wait for it
}

func (f *fakeAI) Ask(ctx context.Context, _ int64, q decode.Question) (*decode.Answer, error) {
	f.mu.Lock()
	f.asked = append(f.asked, q)
	err, reply, hold := f.err, f.reply, f.hold
	f.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if err != nil {
		return nil, err
	}
	if f.refuse != nil {
		if err := f.refuse(q); err != nil {
			return nil, err
		}
	}
	if reply != nil {
		return &decode.Answer{Content: reply(q)}, nil
	}
	if q.Name == "ideas" {
		var in ideasAsk
		if err := json.Unmarshal([]byte(q.User), &in); err != nil {
			return nil, err
		}
		items := []map[string]any{}
		for _, p := range in.Passages {
			words := strings.Fields(p.Text)
			items = append(items, map[string]any{"n": p.N, "keep": !strings.Contains(p.Text, "fragment"),
				"idea": "Idea: " + p.Text[:min(len(p.Text), 40)], "points": []string{"a point"}, "words_to_hide": []string{words[0]}, "question": "What about " + p.Text[:min(len(p.Text), 40)] + "?"})
		}
		b, _ := json.Marshal(map[string]any{"items": items})
		return &decode.Answer{Content: string(b)}, nil
	}
	var in markAsk
	if err := json.Unmarshal([]byte(q.User), &in); err != nil {
		return nil, err
	}
	mark := map[string]Mark{"right": GotIt, "half": Partly}[strings.Fields(in.Answer)[0]]
	if mark == "" {
		mark = Missed
	}
	b, _ := json.Marshal(map[string]any{"mark": mark, "feedback": "Because of the passage.", "next_question": "Another way: " + string(in.NextIfRight)})
	return &decode.Answer{Content: string(b)}, nil
}

func (f *fakeAI) set(fn func(f *fakeAI)) { f.mu.Lock(); fn(f); f.mu.Unlock() }

// count is how many questions named name were asked ("ideas" or "mark").
func (f *fakeAI) count(name string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, q := range f.asked {
		if q.Name == name {
			n++
		}
	}
	return n
}

type harness struct {
	t    *testing.T
	h    http.Handler
	svc  *Service
	db   *sql.DB
	ai   *fakeAI
	box  *mailbox
	post *postman
	logs *bytes.Buffer
	mu   sync.Mutex
	at   time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	d, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	mb := &mailbox{}
	a, err := auth.New(d, mb, auth.Config{
		BaseURL:  "https://penqalam.com",
		Password: auth.PasswordParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, db: d, ai: &fakeAI{}, box: mb, post: &postman{}, logs: &bytes.Buffer{}, at: monday}
	h.svc = New(context.Background(), d, a, h.ai)
	h.svc.now = func() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.at }
	key, err := secret.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	h.svc.UseReminders(Reminders{Mail: h.post, Box: key, BaseURL: "https://penqalam.com", PerDay: 100})
	t.Cleanup(h.svc.jobs.Wait)
	mux := http.NewServeMux()
	a.Routes(mux)
	books.New(d, nil, a).Routes(mux)
	highlights.New(d, a).Routes(mux)
	h.svc.Routes(mux)
	h.h = mux
	log.SetOutput(h.logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	return h
}

func (h *harness) later(d time.Duration) { h.mu.Lock(); h.at = h.at.Add(d); h.mu.Unlock() }

type resp struct {
	code int
	body map[string]any
}

func (r resp) errCode() string { s, _ := r.body["error"].(string); return s }

func (r resp) list(name string) []map[string]any {
	out := []map[string]any{}
	l, _ := r.body[name].([]any)
	for _, x := range l {
		out = append(out, x.(map[string]any))
	}
	return out
}

func (h *harness) do(method, path string, body any, c *http.Cookie) resp {
	h.t.Helper()
	var rdr io.Reader = strings.NewReader("")
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	out := resp{code: rec.Code, body: map[string]any{}}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (h *harness) signIn(email string) *http.Cookie {
	h.t.Helper()
	creds := map[string]string{"email": email, "password": "a password"}
	if r := h.do("POST", "/api/auth/register", creds, nil); r.code != 201 {
		h.t.Fatalf("register: %d %v", r.code, r.body)
	}
	u, _ := url.Parse(h.box.last.URL)
	h.do("POST", "/api/auth/verify", map[string]string{"token": u.Query().Get("token")}, nil)
	req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(`{"email":"`+email+`","password":"a password"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == "penqalam_session" {
			return c
		}
	}
	h.t.Fatalf("login: %d", rec.Code)
	return nil
}

// book adds a book holding the passages, the first being the oldest.
func (h *harness) book(c *http.Cookie, title string, passages ...string) int {
	h.t.Helper()
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": title, "author": "A. Writer"}}, c)
	if r.code != 201 {
		h.t.Fatalf("add book: %d %v", r.code, r.body)
	}
	id := int(r.body["book"].(map[string]any)["id"].(float64))
	for _, p := range passages {
		h.highlight(c, id, p)
	}
	return id
}

func (h *harness) highlight(c *http.Cookie, book int, text string) int {
	h.t.Helper()
	r := h.do("POST", "/api/books/"+strconv.Itoa(book)+"/highlights", map[string]string{"text": text, "pageNumber": "7"}, c)
	if r.code != 201 {
		h.t.Fatalf("add highlight: %d %v", r.code, r.body)
	}
	return int(r.body["highlight"].(map[string]any)["id"].(float64))
}

// review puts the books in review and waits for their ideas.
func (h *harness) review(c *http.Cookie, books ...int) resp {
	h.t.Helper()
	r := h.do("PUT", "/api/review/books", map[string]any{"bookIds": append([]int{}, books...)}, c)
	expect(h.t, r, 200, "")
	h.svc.jobs.Wait()
	return r
}

func (h *harness) count(query string, args ...any) (n int) {
	h.t.Helper()
	if err := h.db.QueryRow(query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

func expect(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.code != code || r.errCode() != errCode {
		t.Fatalf("got %d %q (%v), want %d %q", r.code, r.errCode(), r.body, code, errCode)
	}
}
