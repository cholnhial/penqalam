package highlights

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/books"
	"github.com/cholnhial/penqalam/internal/db"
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

type harness struct {
	t   *testing.T
	h   http.Handler
	db  *sql.DB
	box *mailbox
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
	mux := http.NewServeMux()
	a.Routes(mux)
	books.New(d, nil, a).Routes(mux)
	New(d, a).Routes(mux)
	return &harness{t: t, h: mux, db: d, box: mb}
}

type resp struct {
	code int
	body map[string]any
}

func (r resp) errCode() string { s, _ := r.body["error"].(string); return s }
func (r resp) highlight() map[string]any {
	h, _ := r.body["highlight"].(map[string]any)
	return h
}

func (h *harness) do(method, path string, body any, c *http.Cookie) resp {
	h.t.Helper()
	var rdr io.Reader = strings.NewReader("")
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.RemoteAddr = "198.51.100.7:4000"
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
	if c != nil {
		for _, nc := range rec.Result().Cookies() {
			if nc.Name == c.Name {
				*c = *nc
			}
		}
	}
	return out
}

func (h *harness) signIn(email string) *http.Cookie {
	h.t.Helper()
	creds := map[string]string{"email": email, "password": "a password"}
	if r := h.do("POST", "/api/auth/register", creds, nil); r.code != 201 {
		h.t.Fatalf("register: %d %v", r.code, r.body)
	}
	u, _ := url.Parse(h.box.last.URL)
	if r := h.do("POST", "/api/auth/verify", map[string]string{"token": u.Query().Get("token")}, nil); r.code != 200 {
		h.t.Fatalf("verify: %d", r.code)
	}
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

func (h *harness) book(c *http.Cookie, title string) string {
	h.t.Helper()
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": title, "author": "A. Writer"}}, c)
	if r.code != 201 {
		h.t.Fatalf("add book: %d %v", r.code, r.body)
	}
	return strconv.Itoa(int(r.body["book"].(map[string]any)["id"].(float64)))
}

func expect(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.code != code || r.errCode() != errCode {
		t.Fatalf("got %d %q (%v), want %d %q", r.code, r.errCode(), r.body, code, errCode)
	}
}

func idOf(r resp) string { return strconv.Itoa(int(r.highlight()["id"].(float64))) }

func TestSignedOut(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("GET", "/api/books/1/highlights", nil, nil), 401, "unauthenticated")
	expect(t, h.do("POST", "/api/books/1/highlights", map[string]string{"text": "x"}, nil), 401, "unauthenticated")
	expect(t, h.do("PATCH", "/api/highlights/1", map[string]string{"text": "x"}, nil), 401, "unauthenticated")
	expect(t, h.do("DELETE", "/api/highlights/1", nil, nil), 401, "unauthenticated")
}

func TestAddListPatchDelete(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "The Righteous Mind")

	r := h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "  There’s nothing transcendental about them. ", "pageNumber": "135", "engine": "openai"}, c)
	expect(t, r, 201, "")
	first := r.highlight()
	if first["text"] != "There’s nothing transcendental about them." || first["pageNumber"] != "135" || first["engine"] != "openai" || first["note"] != "" {
		t.Fatalf("added: %v", first)
	}
	hid := idOf(r)

	// Others on other pages, out of order, to check the sorting.
	for _, p := range []string{"12", "", "xii", "135", "2"} {
		expect(t, h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "on page " + p, "pageNumber": p}, c), 201, "")
	}
	r = h.do("GET", "/api/books/"+book+"/highlights", nil, c)
	expect(t, r, 200, "")
	var pages []string
	for _, x := range r.body["highlights"].([]any) {
		pages = append(pages, x.(map[string]any)["pageNumber"].(string)+":"+x.(map[string]any)["text"].(string)[:3])
	}
	if got := strings.Join(pages, " "); got != "xii:on  2:on  12:on  135:The 135:on  :on " {
		t.Fatalf("order: %s", got)
	}

	// The book counts them.
	r = h.do("GET", "/api/books/"+book, nil, c)
	if r.body["book"].(map[string]any)["highlightCount"] != float64(6) {
		t.Fatalf("count: %v", r.body["book"])
	}

	r = h.do("PATCH", "/api/highlights/"+hid, map[string]string{"text": "There’s nothing transcendental", "pageNumber": " 136 ", "note": "Hume"}, c)
	expect(t, r, 200, "")
	if hl := r.highlight(); hl["text"] != "There’s nothing transcendental" || hl["pageNumber"] != "136" || hl["note"] != "Hume" {
		t.Fatalf("patched: %v", hl)
	}
	// A partial patch leaves the rest alone.
	r = h.do("PATCH", "/api/highlights/"+hid, map[string]string{"pageNumber": "135"}, c)
	if hl := r.highlight(); hl["text"] != "There’s nothing transcendental" || hl["note"] != "Hume" || hl["pageNumber"] != "135" {
		t.Fatalf("partial: %v", hl)
	}

	if r := h.do("DELETE", "/api/highlights/"+hid, nil, c); r.code != 204 {
		t.Fatalf("delete: %d", r.code)
	}
	expect(t, h.do("DELETE", "/api/highlights/"+hid, nil, c), 404, "not_found")
	expect(t, h.do("PATCH", "/api/highlights/"+hid, map[string]string{"text": "x"}, c), 404, "not_found")
}

func TestValidation(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "A Book")
	add := func(body map[string]string) resp { return h.do("POST", "/api/books/"+book+"/highlights", body, c) }
	expect(t, add(map[string]string{"text": "   "}), 400, "invalid")
	expect(t, add(map[string]string{"text": strings.Repeat("a", MaxText+1)}), 400, "invalid")
	expect(t, add(map[string]string{"text": "ok", "pageNumber": strings.Repeat("1", MaxPage+1)}), 400, "invalid")
	expect(t, add(map[string]string{"text": "ok", "engine": "carrier-pigeon"}), 400, "invalid")
	r := add(map[string]string{"text": strings.Repeat("é", MaxText)}) // characters, not bytes
	expect(t, r, 201, "")
	expect(t, h.do("PATCH", "/api/highlights/"+idOf(r), map[string]string{"text": ""}, c), 400, "invalid")
	expect(t, h.do("PATCH", "/api/highlights/"+idOf(r), map[string]string{"note": strings.Repeat("n", MaxNote+1)}, c), 400, "invalid")
	expect(t, h.do("POST", "/api/books/999/highlights", map[string]string{"text": "ok"}, c), 404, "not_found")
	expect(t, h.do("GET", "/api/books/nope/highlights", nil, c), 404, "not_found")
}

func TestKeptApart(t *testing.T) {
	h := newHarness(t)
	a := h.signIn("a@example.com")
	b := h.signIn("b@example.com")
	book := h.book(a, "A's book")
	r := h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "mine"}, a)
	hid := idOf(r)
	expect(t, h.do("GET", "/api/books/"+book+"/highlights", nil, b), 404, "not_found")
	expect(t, h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "theirs"}, b), 404, "not_found")
	expect(t, h.do("PATCH", "/api/highlights/"+hid, map[string]string{"text": "changed"}, b), 404, "not_found")
	expect(t, h.do("DELETE", "/api/highlights/"+hid, nil, b), 404, "not_found")
	r = h.do("GET", "/api/books/"+book+"/highlights", nil, a)
	if list := r.body["highlights"].([]any); len(list) != 1 || list[0].(map[string]any)["text"] != "mine" {
		t.Fatalf("a's highlights: %v", list)
	}
}

func TestDeletingTheBookDeletesItsHighlights(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "Gone")
	keep := h.book(c, "Kept")
	h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "one"}, c)
	h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "two"}, c)
	h.do("POST", "/api/books/"+keep+"/highlights", map[string]string{"text": "three"}, c)
	if r := h.do("DELETE", "/api/books/"+book, nil, c); r.code != 204 {
		t.Fatalf("delete book: %d", r.code)
	}
	var n int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM highlights`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("highlights left: %d %v", n, err)
	}
}

func TestRateLimit(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "Busy")
	limited := 0
	for range 130 {
		if h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "again"}, c).code == 429 {
			limited++
		}
	}
	if limited < 5 {
		t.Fatalf("only %d of 130 limited", limited)
	}
}

func TestPageOrder(t *testing.T) {
	list := []Highlight{{ID: 1, PageNumber: "10"}, {ID: 2, PageNumber: "iv"}, {ID: 3, PageNumber: "ix–x"}, {ID: 4, PageNumber: "Plate 3"}, {ID: 5, PageNumber: "9"}, {ID: 6},
		{ID: 7, PageNumber: "11"}, {ID: 8, PageNumber: "10–12"}, {ID: 9, PageNumber: "10–11"}, {ID: 10, PageNumber: "xii–1"}, {ID: 11, PageNumber: "C-3"}}
	SortByPage(list)
	var got []string
	for _, h := range list {
		got = append(got, h.PageNumber)
	}
	if strings.Join(got, ",") != "iv,ix–x,xii–1,9,10,10–11,10–12,11,C-3,Plate 3," {
		t.Fatalf("order: %v", got)
	}
}

// A highlight that carries on to the next page: saved from the first, then given the whole
// text and the pages it spans.
func TestAcrossPages(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "The Righteous Mind")
	r := h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "and so the mind turns to", "pageNumber": "135"}, c)
	expect(t, r, 201, "")
	long := strings.Repeat("—", MaxText) // three bytes each
	r = h.do("PATCH", "/api/highlights/"+idOf(r), map[string]string{"text": long, "pageNumber": "135–136"}, c)
	expect(t, r, 200, "")
	if hl := r.highlight(); hl["text"] != long || hl["pageNumber"] != "135–136" {
		t.Fatalf("patched: page %v", hl["pageNumber"])
	}
	expect(t, h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": long, "pageNumber": "135–136"}, c), 201, "")
}

// A lifted highlight keeps its highlighter's colour (Stage 8); others have none.
func TestColour(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "The Righteous Mind")
	path := "/api/books/" + book + "/highlights"
	r := h.do("POST", path, map[string]string{"text": "in green ink", "pageNumber": "135", "color": "green"}, c)
	expect(t, r, 201, "")
	if r.highlight()["color"] != "green" {
		t.Fatalf("added: %v", r.highlight())
	}
	id := strconv.Itoa(int(r.highlight()["id"].(float64)))
	r = h.do("PATCH", "/api/highlights/"+id, map[string]string{"text": "in green ink still"}, c)
	if r.highlight()["color"] != "green" {
		t.Fatalf("changed: %v", r.highlight())
	}
	if r = h.do("POST", path, map[string]string{"text": "by hand", "pageNumber": "136"}, c); r.highlight()["color"] != "" {
		t.Fatalf("by hand: %v", r.highlight())
	}
	expect(t, h.do("POST", path, map[string]string{"text": "x", "color": "beige"}, c), 400, "invalid")
	list := h.do("GET", path, nil, c).body["highlights"].([]any)
	found := h.do("GET", "/api/highlights/search?q=green", nil, c).body["results"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["color"] != "green" || len(found) != 1 || found[0].(map[string]any)["color"] != "green" {
		t.Fatalf("list %v, search %v", list, found)
	}
}
