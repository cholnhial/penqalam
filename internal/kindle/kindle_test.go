package kindle

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/books"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/highlights"
	"github.com/cholnhial/penqalam/internal/mail"
)

type mailbox struct {
	mu   sync.Mutex
	last mail.LinkData
}

func (m *mailbox) Send(_ context.Context, _, _ string, data any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.last = data.(mail.LinkData)
	return nil
}

type filler struct {
	mu  sync.Mutex
	ids []int64
}

func (f *filler) FillInfo(_ context.Context, _, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ids = append(f.ids, id)
	return nil
}

type harness struct {
	t   *testing.T
	h   http.Handler
	db  *sql.DB
	box *mailbox
	svc *Service
	now time.Time
}

func newHarness(t *testing.T, users string) *harness {
	t.Helper()
	d, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	h := &harness{t: t, db: d, box: &mailbox{}, now: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)}
	a, err := auth.New(d, h.box, auth.Config{
		BaseURL:  "https://penqalam.com",
		Password: auth.PasswordParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.svc = New(d, a, &filler{}, users)
	h.svc.now = func() time.Time { return h.now }
	mux := http.NewServeMux()
	a.Routes(mux)
	books.New(d, nil, a).Routes(mux)
	highlights.New(d, a).Routes(mux)
	h.svc.Routes(mux)
	h.h = mux
	return h
}

type resp struct {
	code int
	body map[string]any
	rec  *httptest.ResponseRecorder
}

// do sends a request as the web app (cookie) or the Kindle app (token), or as nobody.
func (h *harness) do(method, path string, body any, as any) resp {
	h.t.Helper()
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, bytes.NewReader(b))
	req.RemoteAddr = "198.51.100.7:4000"
	req.Header.Set("Content-Type", "application/json")
	switch v := as.(type) {
	case *http.Cookie:
		req.AddCookie(v)
	case string:
		req.Header.Set("Authorization", "Bearer "+v)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	out := resp{code: rec.Code, body: map[string]any{}, rec: rec}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (h *harness) want(r resp, code int, errCode string) resp {
	h.t.Helper()
	if got, _ := r.body["error"].(string); r.code != code || got != errCode {
		h.t.Fatalf("got %d %v, want %d %q", r.code, r.body, code, errCode)
	}
	return r
}

func (h *harness) signIn(email string) *http.Cookie {
	h.t.Helper()
	creds := map[string]string{"email": email, "password": "a password"}
	h.want(h.do("POST", "/api/auth/register", creds, nil), 201, "")
	u, _ := url.Parse(h.box.last.URL)
	h.want(h.do("POST", "/api/auth/verify", map[string]string{"token": u.Query().Get("token")}, nil), 200, "")
	for _, c := range h.do("POST", "/api/auth/login", creds, nil).rec.Result().Cookies() {
		if c.Name == "penqalam_session" {
			return c
		}
	}
	h.t.Fatal("no session")
	return nil
}

func (h *harness) link(c *http.Cookie) string {
	h.t.Helper()
	code := h.want(h.do("POST", "/api/kindle/code", nil, c), 200, "").body["code"]
	return h.want(h.do("POST", "/api/kindle/app/link", map[string]any{"code": code}, nil), 200, "").body["token"].(string)
}

type hl = map[string]any

func book(asin, title string, hs ...hl) map[string]any {
	return map[string]any{"asin": asin, "title": title, "author": "Cal Newport", "annotated": "Monday December 21, 2026", "highlights": hs, "last": true}
}

func h1(text, note string) hl { return hl{"id": "k1", "text": text, "note": note, "location": 35} }

// counts checks the numbers an import reports.
func (h *harness) counts(r resp, want string) {
	h.t.Helper()
	h.want(r, 200, "")
	got := fmt.Sprintf("added %v updated %v kept %v removed %v skipped %v", r.body["added"], r.body["updated"], r.body["kept"], r.body["removed"], r.body["skipped"])
	if got != want {
		h.t.Fatalf("got %s, want %s", got, want)
	}
}

func (h *harness) library(c *http.Cookie) []any {
	h.t.Helper()
	return h.want(h.do("GET", "/api/books", nil, c), 200, "").body["books"].([]any)
}

func (h *harness) saved(c *http.Cookie, i int) []any {
	h.t.Helper()
	id := h.library(c)[i].(map[string]any)["id"]
	return h.want(h.do("GET", fmt.Sprintf("/api/books/%v/highlights", id), nil, c), 200, "").body["highlights"].([]any)
}

const send = "/api/kindle/app/books"

func TestOffUnlessListed(t *testing.T) {
	for users, on := range map[string]bool{"": false, "*": true, "b@example.com, A@example.com": true, "b@example.com": false} {
		h := newHarness(t, users)
		c := h.signIn("a@example.com")
		if r := h.do("GET", "/api/kindle", nil, c); r.body["enabled"] != on {
			t.Errorf("%q: %v", users, r.body)
		}
		if !on {
			h.want(h.do("POST", "/api/kindle/code", nil, c), 403, "kindle_off")
		}
	}
	h := newHarness(t, "*")
	h.want(h.do("GET", "/api/kindle", nil, nil), 401, "unauthenticated")
}

func TestLinking(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	code := h.do("POST", "/api/kindle/code", nil, c).body["code"]
	r := h.want(h.do("POST", "/api/kindle/app/link", map[string]any{"code": code}, nil), 200, "")
	if r.body["email"] != "a@example.com" {
		t.Errorf("the app must be able to show whose account this is: %v", r.body)
	}
	token := r.body["token"].(string)
	h.want(h.do("POST", "/api/kindle/app/link", map[string]any{"code": code}, nil), 400, "bad_code") // once only
	h.want(h.do("GET", "/api/kindle/app/me", nil, token), 200, "")

	old := h.do("POST", "/api/kindle/code", nil, c).body["code"]
	h.now = h.now.Add(5*time.Minute + time.Second)
	h.want(h.do("POST", "/api/kindle/app/link", map[string]any{"code": old}, nil), 400, "bad_code")

	// The token imports and nothing else; the session cookie isn't a token.
	for _, p := range []string{"/api/books", "/api/export", "/api/auth/me", "/api/kindle"} {
		h.want(h.do("GET", p, nil, token), 401, "unauthenticated")
	}
	h.want(h.do("GET", "/api/kindle/app/me", nil, c), 401, "not_linked")
	h.want(h.do("POST", send, book("B01", "Deep Work"), c), 401, "not_linked")

	// A new link replaces the old one; unlinking stops it at once.
	second := h.link(c)
	h.want(h.do("GET", "/api/kindle/app/me", nil, token), 401, "not_linked")
	if h.do("GET", "/api/kindle", nil, c).body["linked"] != true {
		t.Error("should show as linked")
	}
	h.want(h.do("DELETE", "/api/kindle/link", nil, c), 204, "")
	h.want(h.do("GET", "/api/kindle/app/me", nil, second), 401, "not_linked")
	third := h.link(c)
	h.want(h.do("DELETE", "/api/kindle/app/link", nil, third), 204, "")
	h.want(h.do("GET", "/api/kindle/app/me", nil, third), 401, "not_linked")

	// Nothing usable is stored.
	var n int
	h.db.QueryRow(`SELECT COUNT(*) FROM kindle_links WHERE CAST(token_hash AS TEXT) = ?`, second).Scan(&n)
	if n != 0 {
		t.Error("token stored in the clear")
	}
}

func TestTurnedOffAfterLinking(t *testing.T) {
	h := newHarness(t, "*")
	token := h.link(h.signIn("a@example.com"))
	h.svc.users = ""
	h.want(h.do("POST", send, book("B01", "Deep Work"), token), 403, "kindle_off")
}

func TestOldAppMustUpdate(t *testing.T) {
	h := newHarness(t, "*")
	token := h.link(h.signIn("a@example.com"))
	req := httptest.NewRequest("GET", "/api/kindle/app/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Kindle-App", "0")
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	if rec.Code != 426 || !strings.Contains(rec.Body.String(), "update_required") {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestImportAndRepeat(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	b := book("B01", "Deep Work: Rules (A Series Book 1)", h1("Words", "Mine"), hl{"id": "k2", "text": "More", "page": "12", "location": 90},
		hl{"id": "k3", "note": "A note on its own", "location": 95}, hl{"id": "k4", "location": 99})
	r := h.do("POST", send, b, token)
	h.counts(r, "added 3 updated 0 kept 0 removed 0 skipped 1")
	if r.body["newBook"] != true {
		t.Error("should be a new book")
	}
	lib := h.library(c)
	if len(lib) != 1 || lib[0].(map[string]any)["infoMissing"] != true || lib[0].(map[string]any)["highlightCount"] != 3.0 {
		t.Fatalf("library: %v", lib)
	}
	got := map[string]map[string]any{}
	for _, x := range h.saved(c, 0) {
		got[x.(map[string]any)["text"].(string)] = x.(map[string]any)
	}
	if got["Words"]["note"] != "Mine" || got["Words"]["location"] != 35.0 || got["Words"]["engine"] != "kindle" || got["More"]["pageNumber"] != "12" {
		t.Errorf("saved: %v", got)
	}
	if got["A note on its own"] == nil {
		t.Error("a note without a passage is lost")
	}
	// The phone lost the answer and sends it again.
	r = h.do("POST", send, b, token)
	h.counts(r, "added 0 updated 0 kept 3 removed 0 skipped 1")
	if r.body["newBook"] != false || len(h.library(c)) != 1 || len(h.saved(c, 0)) != 3 {
		t.Error("repeating added something")
	}
}

func TestChangedOnKindle(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	h.do("POST", send, book("B01", "Deep Work", h1("Words", "")), token)
	h.counts(h.do("POST", send, book("B01", "Deep Work", h1("Words and more", "New note")), token), "added 0 updated 1 kept 0 removed 0 skipped 0")
	if x := h.saved(c, 0)[0].(map[string]any); x["text"] != "Words and more" || x["note"] != "New note" {
		t.Errorf("%v", x)
	}
	// Edited in Penqalam: that version stays, whatever Kindle says later.
	id := h.saved(c, 0)[0].(map[string]any)["id"]
	h.want(h.do("PATCH", fmt.Sprintf("/api/highlights/%v", id), map[string]string{"note": "Edited here"}, c), 200, "")
	h.counts(h.do("POST", send, book("B01", "Deep Work", h1("Changed again", "x")), token), "added 0 updated 0 kept 1 removed 0 skipped 0")
	if x := h.saved(c, 0)[0].(map[string]any); x["text"] != "Words and more" || x["note"] != "Edited here" {
		t.Errorf("an edit was lost: %v", x)
	}
	// Gone from Kindle: stays here.
	h.do("POST", send, book("B01", "Deep Work"), token)
	if len(h.saved(c, 0)) != 1 {
		t.Error("deleted because Kindle no longer has it")
	}
}

func TestDeletedHereStaysDeleted(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	b := book("B01", "Deep Work", h1("Words", ""), hl{"id": "k2", "text": "Two"})
	h.do("POST", send, b, token)
	for _, x := range h.saved(c, 0) {
		if m := x.(map[string]any); m["text"] == "Words" {
			h.want(h.do("DELETE", fmt.Sprintf("/api/highlights/%v", m["id"]), nil, c), 204, "")
		}
	}
	h.counts(h.do("POST", send, b, token), "added 0 updated 0 kept 1 removed 1 skipped 0")

	h.want(h.do("DELETE", fmt.Sprintf("/api/books/%v", h.library(c)[0].(map[string]any)["id"]), nil, c), 204, "")
	h.counts(h.do("POST", send, b, token), "added 0 updated 0 kept 0 removed 2 skipped 0")
	if len(h.library(c)) != 0 {
		t.Error("the deleted book came back")
	}
	r := h.do("POST", "/api/kindle/app/plan", map[string]any{"all": true, "books": []any{hl{"asin": "B01", "annotated": ""}}}, token)
	if len(r.body["read"].([]any)) != 0 {
		t.Error("no need to read a book that was deleted here")
	}
}

func TestJoinsABookAlreadyThere(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	for _, m := range []map[string]string{{"title": "Deep Work", "author": "Cal Newport"}, {"title": "Emma", "author": "Jane Austen"}} {
		h.want(h.do("POST", "/api/books", map[string]any{"manual": m}, c), 201, "")
	}
	r := h.do("POST", send, book("B01", "Deep Work: Rules for Focused Success", h1("Words", "")), token)
	if r.body["newBook"] != false || len(h.library(c)) != 2 {
		t.Errorf("should join the paper copy: %v", r.body)
	}
	// Same title, another author: another book.
	if r := h.do("POST", send, book("B02", "Emma", h1("Words", "")), token); r.body["newBook"] != true || len(h.library(c)) != 3 {
		t.Errorf("joined someone else's Emma: %v", r.body)
	}
	// Two Kindle editions stay two books.
	if r := h.do("POST", send, book("B03", "Deep Work", h1("Words", "")), token); r.body["newBook"] != true {
		t.Errorf("%v", r.body)
	}
}

func TestReadersKeptApart(t *testing.T) {
	h := newHarness(t, "*")
	a, b := h.signIn("a@example.com"), h.signIn("b@example.com")
	ta, tb := h.link(a), h.link(b)
	h.do("POST", send, book("B01", "Deep Work", h1("From A", "")), ta)
	h.counts(h.do("POST", send, book("B01", "Deep Work", h1("From B", "")), tb), "added 1 updated 0 kept 0 removed 0 skipped 0")
	if x := h.saved(a, 0); len(x) != 1 || x[0].(map[string]any)["text"] != "From A" {
		t.Errorf("%v", x)
	}
}

func TestPlanReadsOnlyWhatChanged(t *testing.T) {
	h := newHarness(t, "*")
	token := h.link(h.signIn("a@example.com"))
	plan := func(asin, annotated string, all bool) bool {
		r := h.want(h.do("POST", "/api/kindle/app/plan", map[string]any{"all": all, "books": []any{hl{"asin": asin, "annotated": annotated}}}, token), 200, "")
		return len(r.body["read"].([]any)) == 1
	}
	read := func(asin, annotated string, last bool) {
		b := book(asin, "Book "+asin, h1("Words", ""))
		b["annotated"], b["last"] = annotated, last
		h.want(h.do("POST", send, b, token), 200, "")
	}
	const old, today = "Tuesday March 3, 2026", "Thursday December 24, 2026"
	check := func(what string, got, want bool) {
		t.Helper()
		if got != want {
			t.Errorf("%s: read = %v", what, got)
		}
	}
	check("new book", plan("B01", old, false), true)
	read("B01", old, false)
	check("only partly read", plan("B01", old, false), true)
	read("B01", old, true)
	check("unchanged", plan("B01", old, false), false)
	check("read everything", plan("B01", old, true), true)
	check("highlighted since", plan("B01", today, false), true)
	check("no date", plan("B01", "", false), true)

	read("B02", today, true)
	check("read on the day it was highlighted", plan("B02", today, false), true)
	h.now = h.now.Add(72 * time.Hour)
	check("not read again since that day", plan("B02", today, false), true)
	read("B02", today, true)
	check("read well after that day", plan("B02", today, false), false)

	// A date we can't parse: safe only once it has stood for two days before a full read.
	const jp = "2026年12月24日"
	read("B03", jp, true)
	check("unknown date, just seen", plan("B03", jp, false), true)
	h.now = h.now.Add(49 * time.Hour)
	read("B03", jp, true)
	check("unknown date, stood two days", plan("B03", jp, false), false)
}

func TestValidationAndSize(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	h.want(h.do("POST", send, book("", "Deep Work"), token), 400, "invalid")
	h.want(h.do("POST", send, book("B01", " "), token), 400, "invalid")
	h.want(h.do("POST", send, book("../x", "T"), token), 400, "invalid")
	many := make([]hl, MaxBatch+1)
	for i := range many {
		many[i] = hl{"id": fmt.Sprint("k", i), "text": "x"}
	}
	h.want(h.do("POST", send, book("B01", "T", many...), token), 400, "invalid")
	h.counts(h.do("POST", send, book("B01", "T", many[:MaxBatch]...), token), "added 500 updated 0 kept 0 removed 0 skipped 0")
	h.counts(h.do("POST", send, book("B01", "T", hl{"text": "no id"}, hl{"id": "k1", "text": "x"}, hl{"id": "k1", "text": "x"}), token), "added 0 updated 0 kept 2 removed 0 skipped 1")

	long := strings.Repeat("é", MaxText+10)
	h.do("POST", send, book("B09", "Long", hl{"id": "k", "text": long}), token)
	h.counts(h.do("POST", send, book("B09", "Long", hl{"id": "k", "text": long}), token), "added 0 updated 0 kept 1 removed 0 skipped 0")
}

func TestDoneAndFilling(t *testing.T) {
	h := newHarness(t, "*")
	c := h.signIn("a@example.com")
	token := h.link(c)
	h.do("POST", send, book("B01", "Deep Work", h1("Words", "")), token)
	h.want(h.do("POST", "/api/kindle/app/done", map[string]any{"books": 1, "highlights": 1}, token), 204, "")
	if r := h.do("GET", "/api/kindle", nil, c); r.body["lastSyncAt"] != float64(h.now.Unix()) || r.body["lastBooks"] != 1.0 || r.body["lastHighlights"] != 1.0 {
		t.Errorf("%v", r.body)
	}
	f := h.svc.fill.(*filler)
	h.svc.fillEvery = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.svc.Run(ctx); close(done) }()
	for i := 0; i < 200; i++ {
		f.mu.Lock()
		n := len(f.ids)
		f.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if len(f.ids) != 1 {
		t.Errorf("looked up %v, want the one new book once", f.ids)
	}
}

func TestSameAuthor(t *testing.T) {
	for _, c := range []struct {
		stored, kindle string
		want           bool
	}{
		{`["Cal Newport"]`, "Cal Newport", true}, {`["Cal Newport"]`, "Newport, Cal", true},
		{`["Neil Gaiman","Terry Pratchett"]`, "Terry Pratchett and Neil Gaiman", true},
		{`["John Smith"]`, "John Doe", false}, {`[]`, "John Doe", true}, {`["John Smith"]`, "", true},
	} {
		if got := sameAuthor(c.stored, c.kindle); got != c.want {
			t.Errorf("%s and %q: %v", c.stored, c.kindle, got)
		}
	}
}
