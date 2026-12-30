package books

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/catalog"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/mail"
)

// --- fakes ---

type fakeCatalog struct {
	mu      sync.Mutex
	isbn    map[string]*catalog.Info
	search  []catalog.Info
	err     error // returned by every call when set
	queries []string
	failFor string // searches with this in them are unavailable
}

func (f *fakeCatalog) ByISBN(_ context.Context, isbn string) (*catalog.Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	if i, ok := f.isbn[isbn]; ok {
		cp := *i
		return &cp, nil
	}
	return nil, catalog.ErrNotFound
}

func (f *fakeCatalog) Search(_ context.Context, q string) ([]catalog.Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	if f.failFor != "" && strings.Contains(q, f.failFor) {
		return nil, catalog.ErrUnavailable
	}
	if f.err != nil {
		return nil, f.err
	}
	return append([]catalog.Info{}, f.search...), nil
}

func (f *fakeCatalog) Cover(_ context.Context, src, id, size string) ([]byte, string, error) {
	if src == "ol" && id == "1" {
		return []byte{0xFF, 0xD8, 0xFF}, "image/jpeg", nil
	}
	if src == "ol" && id == "2" {
		return nil, "", catalog.ErrNotFound
	}
	return nil, "", catalog.ErrBadCover
}

func (f *fakeCatalog) set(fn func(f *fakeCatalog)) { f.mu.Lock(); fn(f); f.mu.Unlock() }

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

var remains = catalog.Info{
	Title: "The Remains of the Day", Authors: []string{"Kazuo Ishiguro"}, ISBN: "9780571258246",
	Publisher: "Faber", Published: "2005", PageCount: 258, Source: "openlibrary", SourceID: "OL28443817M", CoverKey: "ol:12397925",
}

type harness struct {
	t   *testing.T
	svc *Service
	h   http.Handler
	cat *fakeCatalog
	box *mailbox
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	d, err := db.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	box := &mailbox{}
	a, err := auth.New(d, box, auth.Config{
		BaseURL:  "https://penqalam.com",
		Password: auth.PasswordParams{Memory: 64, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32},
	})
	if err != nil {
		t.Fatal(err)
	}
	cat := &fakeCatalog{isbn: map[string]*catalog.Info{remains.ISBN: &remains}, search: []catalog.Info{remains}}
	mux := http.NewServeMux()
	a.Routes(mux)
	svc := New(d, cat, a)
	svc.Routes(mux)
	return &harness{t: t, svc: svc, h: mux, cat: cat, box: box}
}

type resp struct {
	code int
	body map[string]any
	raw  *httptest.ResponseRecorder
}

func (r resp) book() map[string]any { b, _ := r.body["book"].(map[string]any); return b }
func (r resp) errCode() string      { s, _ := r.body["error"].(string); return s }

func (h *harness) do(method, path string, body any, c *http.Cookie) resp {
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
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	out := resp{code: rec.Code, body: map[string]any{}, raw: rec}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// signIn registers, confirms and logs in a user, returning the session cookie.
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
	r := h.do("POST", "/api/auth/login", creds, nil)
	for _, c := range r.raw.Result().Cookies() {
		if c.Name == "penqalam_session" {
			return c
		}
	}
	h.t.Fatalf("login: %d", r.code)
	return nil
}

func expect(t *testing.T, r resp, code int, errCode string) {
	t.Helper()
	if r.code != code || r.errCode() != errCode {
		t.Fatalf("got %d %q (%v), want %d %q", r.code, r.errCode(), r.body, code, errCode)
	}
}

func idOf(b map[string]any) string { return strconv.Itoa(int(b["id"].(float64))) }

// --- tests ---

func TestSignedOut(t *testing.T) {
	h := newHarness(t)
	for _, p := range []string{"/api/books", "/api/catalog/search?q=remains", "/api/catalog/isbn/9780571258246", "/api/covers/ol/1"} {
		expect(t, h.do("GET", p, nil, nil), 401, "unauthenticated")
	}
	expect(t, h.do("POST", "/api/books", map[string]any{"info": remains}, nil), 401, "unauthenticated")
}

func TestCatalogEndpoints(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")

	r := h.do("GET", "/api/catalog/search?q=remains", nil, c)
	expect(t, r, 200, "")
	if res := r.body["results"].([]any); len(res) != 1 || res[0].(map[string]any)["coverKey"] != "ol:12397925" {
		t.Fatalf("results = %v", r.body)
	}
	expect(t, h.do("GET", "/api/catalog/search?q=r", nil, c), 400, "query_too_short")

	r = h.do("GET", "/api/catalog/isbn/978-0-571-25824-6", nil, c)
	expect(t, r, 200, "")
	if r.body["info"].(map[string]any)["title"] != "The Remains of the Day" {
		t.Fatalf("info = %v", r.body)
	}
	expect(t, h.do("GET", "/api/catalog/isbn/9780571258247", nil, c), 400, "invalid_isbn")
	expect(t, h.do("GET", "/api/catalog/isbn/9780140144321", nil, c), 404, "not_found")

	h.cat.set(func(f *fakeCatalog) { f.err = catalog.ErrUnavailable })
	expect(t, h.do("GET", "/api/catalog/search?q=remains", nil, c), 503, "catalog_unavailable")
	expect(t, h.do("GET", "/api/catalog/isbn/9780571258246", nil, c), 503, "catalog_unavailable")
}

func TestCovers(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")
	r := h.do("GET", "/api/covers/ol/1?size=S", nil, c)
	if r.code != 200 || r.raw.Header().Get("Content-Type") != "image/jpeg" ||
		!strings.Contains(r.raw.Header().Get("Cache-Control"), "private") {
		t.Fatalf("cover: %d %v", r.code, r.raw.Header())
	}
	expect(t, h.do("GET", "/api/covers/ol/2", nil, c), 404, "not_found")
	expect(t, h.do("GET", "/api/covers/zz/1", nil, c), 400, "bad_cover")
}

func TestAddListOpenDelete(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")

	r := h.do("GET", "/api/books", nil, c)
	expect(t, r, 200, "")
	if len(r.body["books"].([]any)) != 0 || r.body["continue"] != nil {
		t.Fatalf("empty library = %v", r.body)
	}

	r = h.do("POST", "/api/books", map[string]any{"info": remains}, c)
	expect(t, r, 201, "")
	first := r.book()
	if first["title"] != "The Remains of the Day" || first["infoMissing"] != false || first["coverKey"] != "ol:12397925" {
		t.Fatalf("book = %v", first)
	}
	color := first["coverColor"].(string)
	found := false
	for _, c := range CoverColors {
		found = found || c == color
	}
	if !found {
		t.Fatalf("cover colour %q not from the palette", color)
	}

	// Same ISBN (any form), or same catalog record: already added, and the existing book comes back.
	dup := remains
	dup.SourceID = "OLother"
	r = h.do("POST", "/api/books", map[string]any{"info": dup}, c)
	expect(t, r, 409, "already_added")
	if idOf(r.book()) != idOf(first) {
		t.Fatal("409 should return the existing book")
	}
	sameRecord := remains
	sameRecord.ISBN = ""
	expect(t, h.do("POST", "/api/books", map[string]any{"info": sameRecord}, c), 409, "already_added")

	second := h.do("POST", "/api/books", map[string]any{"info": catalog.Info{Title: "Second", Source: "openlibrary", SourceID: "OL2M"}}, c).book()

	// Newest first while nothing has been opened; no Continue card yet.
	r = h.do("GET", "/api/books", nil, c)
	list := r.body["books"].([]any)
	if len(list) != 2 || idOf(list[0].(map[string]any)) != idOf(second) || r.body["continue"] != nil {
		t.Fatalf("list = %v", r.body)
	}

	// Opening a book puts it first without choosing a current read.
	r = h.do("GET", "/api/books/"+idOf(first), nil, c)
	expect(t, r, 200, "")
	if r.book()["lastOpenedAt"].(float64) == 0 {
		t.Fatal("open should set lastOpenedAt")
	}
	r = h.do("GET", "/api/books", nil, c)
	if idOf(r.body["books"].([]any)[0].(map[string]any)) != idOf(first) || r.body["continue"] != nil {
		t.Fatalf("after open = %v", r.body)
	}

	// Pinning is explicit and survives browsing another book and repeated requests.
	for _, b := range []map[string]any{second, first, first} {
		expect(t, h.do("PUT", "/api/books/"+idOf(b)+"/current", nil, c), 204, "")
		if got := h.do("GET", "/api/books", nil, c).body["continue"]; idOf(got.(map[string]any)) != idOf(b) {
			t.Fatalf("current = %v", got)
		}
	}
	if h.do("GET", "/api/books/"+idOf(second), nil, c).book()["current"] != false ||
		h.do("GET", "/api/books/"+idOf(first), nil, c).book()["current"] != true {
		t.Fatal("browsing changed current read")
	}

	// Another user can't see, pin or delete it.
	other := h.signIn("other@example.com")
	expect(t, h.do("PUT", "/api/books/"+idOf(first)+"/current", nil, other), 404, "not_found")
	expect(t, h.do("GET", "/api/books/"+idOf(first), nil, other), 404, "not_found")
	expect(t, h.do("DELETE", "/api/books/"+idOf(first), nil, other), 404, "not_found")
	if n := len(h.do("GET", "/api/books", nil, other).body["books"].([]any)); n != 0 {
		t.Fatalf("other user sees %d books", n)
	}
	// ...and can add the same book to their own library.
	expect(t, h.do("POST", "/api/books", map[string]any{"info": remains}, other), 201, "")

	if r := h.do("DELETE", "/api/books/"+idOf(first), nil, c); r.code != 204 {
		t.Fatalf("delete = %d", r.code)
	}
	expect(t, h.do("GET", "/api/books/"+idOf(first), nil, c), 404, "not_found")
	if h.do("GET", "/api/books", nil, c).body["continue"] != nil {
		t.Fatal("deleting the current book should clear the selection")
	}
	expect(t, h.do("GET", "/api/books/abc", nil, c), 404, "not_found")
}

func TestAddValidation(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")
	bad := []catalog.Info{
		{Title: "", Source: "openlibrary"},
		{Title: "X", Source: "somewhere"},
		{Title: "X", Source: "openlibrary", ISBN: "123"},
		{Title: "X", Source: "openlibrary", CoverKey: "kd:abcDEF12345"}, // only the Kindle app sets these
		{Title: "X", Source: "openlibrary", CoverKey: "ol:../../x"},
		{Title: "X", Source: "openlibrary", SourceID: "OL1M/../../"},
	}
	for _, info := range bad {
		r := h.do("POST", "/api/books", map[string]any{"info": info}, c)
		if r.code != 400 {
			t.Errorf("%+v accepted: %d", info, r.code)
		}
	}
	expect(t, h.do("POST", "/api/books", map[string]any{}, c), 400, "invalid_book")
	expect(t, h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "  "}}, c), 400, "invalid_book")
	expect(t, h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "X", "isbn": "nope"}}, c), 400, "invalid_isbn")

	// An Open Library book may come with Google's cover.
	expect(t, h.do("POST", "/api/books", map[string]any{"info": catalog.Info{Title: "Y", Source: "openlibrary", SourceID: "OL2M", CoverKey: "gb:abcDEF12345"}}, c), 201, "")

	// Long and messy values are trimmed, not rejected.
	r := h.do("POST", "/api/books", map[string]any{"info": catalog.Info{
		Title: "  A\n\ttitle  " + strings.Repeat("x", 400), Source: "googlebooks", SourceID: "abcDEF12345", CoverKey: "gb:abcDEF12345",
	}}, c)
	expect(t, r, 201, "")
	if title := r.book()["title"].(string); !strings.HasPrefix(title, "A title x") || len([]rune(title)) != 300 {
		t.Fatalf("title = %q", title)
	}
}

func TestManualBookAndRefresh(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")

	// Typed in while the catalogs were down: shown with a colour cover and missing info.
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "the remains of the day", "author": "Kazuo Ishiguro"}}, c)
	expect(t, r, 201, "")
	b := r.book()
	if b["infoMissing"] != true || b["source"] != "manual" || b["coverKey"] != "" || b["coverColor"] == "" {
		t.Fatalf("manual book = %v", b)
	}
	id := idOf(b)

	// Catalogs still down: stays missing.
	h.cat.set(func(f *fakeCatalog) { f.err = catalog.ErrUnavailable })
	expect(t, h.do("POST", "/api/books/"+id+"/refresh", nil, c), 503, "catalog_unavailable")
	if h.do("GET", "/api/books/"+id, nil, c).book()["infoMissing"] != true {
		t.Fatal("still missing after a failed refresh")
	}

	// Catalog answers, but only with a different book: not accepted.
	h.cat.set(func(f *fakeCatalog) {
		f.err = nil
		f.search = []catalog.Info{{Title: "Remains", Source: "openlibrary", SourceID: "OL9M"}}
	})
	expect(t, h.do("POST", "/api/books/"+id+"/refresh", nil, c), 404, "not_found")

	// The right book: info and cover fill in, the colour stays, missing clears.
	h.cat.set(func(f *fakeCatalog) { f.search = []catalog.Info{{Title: "Other"}, remains} })
	r = h.do("POST", "/api/books/"+id+"/refresh", nil, c)
	expect(t, r, 200, "")
	nb := r.book()
	if nb["infoMissing"] != false || nb["coverKey"] != "ol:12397925" || nb["isbn"] != remains.ISBN ||
		nb["source"] != "openlibrary" || nb["coverColor"] != b["coverColor"] || nb["pageCount"].(float64) != 258 {
		t.Fatalf("refreshed = %v", nb)
	}
	if q := h.cat.queries[len(h.cat.queries)-1]; q != "the remains of the day Kazuo Ishiguro" {
		t.Errorf("search query = %q", q)
	}
}

func TestRefreshByISBNAndDuplicateISBN(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("reader@example.com")
	// Scanned while the catalogs were down: the ISBN is kept, so the refresh uses it.
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "Some title", "isbn": "9780571258246"}}, c)
	expect(t, r, 201, "")
	id := idOf(r.book())
	r = h.do("POST", "/api/books/"+id+"/refresh", nil, c)
	expect(t, r, 200, "")
	if r.book()["title"] != "The Remains of the Day" || r.book()["infoMissing"] != false {
		t.Fatalf("refreshed = %v", r.body)
	}

	// A typed-in book whose refresh finds an ISBN the user already has keeps no ISBN
	// instead of failing.
	other := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "The Remains of the Day"}}, c)
	expect(t, other, 201, "")
	r = h.do("POST", "/api/books/"+idOf(other.book())+"/refresh", nil, c)
	expect(t, r, 200, "")
	if r.book()["isbn"] != "" || r.book()["infoMissing"] != false {
		t.Fatalf("duplicate-ISBN refresh = %v", r.book())
	}
}

func TestSameTitle(t *testing.T) {
	yes := [][2]string{{"The Remains of the Day", "remains of the day"}, {"Dune!", "dune"}, {"Café", "CAFÉ"}}
	no := [][2]string{{"Dune", "Dune Messiah"}, {"", ""}, {"The", ""}}
	for _, p := range yes {
		if !sameTitle(p[0], p[1]) {
			t.Errorf("%q vs %q should match", p[0], p[1])
		}
	}
	for _, p := range no {
		if sameTitle(p[0], p[1]) {
			t.Errorf("%q vs %q should not match", p[0], p[1])
		}
	}
}

// Kindle titles carry their subtitle and series: "Deep Work: Rules for … (A Series Book 1)".
func TestRefreshLongTitle(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.cat.set(func(f *fakeCatalog) { f.search = []catalog.Info{{Title: "Other"}, remains} })
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": remains.Title + ": A Long Subtitle (A Series Book 1)"}}, c)
	id := strconv.Itoa(int(r.body["book"].(map[string]any)["id"].(float64)))
	r = h.do("POST", "/api/books/"+id+"/refresh", nil, c)
	b := r.body["book"].(map[string]any)
	if r.code != 200 || b["infoMissing"] == true || b["title"] != remains.Title+": A Long Subtitle (A Series Book 1)" {
		t.Fatalf("found by its short title, it keeps its own: %d %v", r.code, r.body)
	}
}

// What a Kindle title is looked up by, and which result it takes.
func TestLookupKindleTitles(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	by := func(title, subtitle, author, cover string) catalog.Info {
		return catalog.Info{Title: title, Subtitle: subtitle, Authors: []string{author}, ISBN: "9780306406157", CoverKey: cover, Source: "openlibrary", SourceID: "OL1M"}
	}
	for _, tc := range []struct {
		name, title, author string
		found               []catalog.Info
		cover, isbn         string // cover "" means not found
	}{
		{"another author", "Sapiens: A Graphic History", "Yuval Noah Harari", []catalog.Info{by("Sapiens", "", "Someone Else", "ol:1")}, "", ""},
		{"the right volume, though another comes first", "Binti: The Night Masquerade", "Nnedi Okorafor",
			[]catalog.Info{by("Binti", "The Complete Trilogy", "Nnedi Okorafor", "ol:1"), by("Binti: The Night Masquerade", "", "Nnedi Okorafor", "ol:2")}, "ol:2", "9780306406157"},
		{"the same subtitle, kept apart", "Chaos: Making a New Science", "James Gleick",
			[]catalog.Info{by("Chaos", "The Other One", "James Gleick", "ol:1"), by("Chaos", "making a new science", "James Gleick", "ol:2")}, "ol:2", "9780306406157"},
		{"sold with another subtitle: the cover, but not that edition's ISBN", "Behave: The bestselling exploration of why humans behave", "Robert M Sapolsky",
			[]catalog.Info{by("Behave", "The Biology of Humans at Our Best and Worst", "Robert M. Sapolsky", "ol:3")}, "ol:3", ""},
		{"one with a cover first", "Dopamine Nation: Why our Addiction", "Dr Anna Lembke",
			[]catalog.Info{by("Dopamine Nation", "", "Anna Lembke", ""), by("Dopamine Nation", "", "Anna Lembke", "ol:4")}, "ol:4", "9780306406157"},
		{"a closer title without a cover", "Games People Play: The Psychology of Human Relationships", "Eric Berne",
			[]catalog.Info{by("Games People Play: The Psychology of Human Relationships", "", "Eric Berne", ""), by("Games People Play", "", "Eric Berne", "ol:7")}, "ol:7", "9780306406157"},
		{"an edition", "The DevOps Handbook, 2nd Edition: How to Create World-Class Agility", "Gene Kim, Jez Humble, and Nicole Forsgren",
			[]catalog.Info{by("The DevOps handbook", "", "Gene Kim", "ol:5")}, "ol:5", "9780306406157"},
		{"British spelling", "The African Origin of Civilization: Myth or Reality", "Cheikh Anta Diop and Mercer Cook",
			[]catalog.Info{by("African origin of civilisation", "", "Cheikh Anta Diop", "ol:6")}, "ol:6", "9780306406157"},
	} {
		h.cat.set(func(f *fakeCatalog) { f.search, f.queries = tc.found, nil })
		r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": tc.title, "author": tc.author}}, c)
		id := idOf(r.book())
		r = h.do("POST", "/api/books/"+id+"/refresh", nil, c)
		if tc.cover == "" {
			expect(t, r, 404, "not_found")
			continue
		}
		b := r.book()
		isbn, _ := b["isbn"].(string)
		if r.code != 200 || b["coverKey"] != tc.cover || isbn != tc.isbn || b["title"] != tc.title {
			t.Errorf("%s: %d %v", tc.name, r.code, r.body)
		}
		h.do("DELETE", "/api/books/"+id, nil, c)
	}
}

// An edition without a cover gets one from another edition of the same book.
func TestCoverFromAnotherEdition(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	bare := catalog.Info{Title: "Programming Pearls", Authors: []string{"Joe Bentley"}, ISBN: "9788177588583", Publisher: "Pearson", Source: "openlibrary", SourceID: "OL1M"}
	h.cat.set(func(f *fakeCatalog) {
		f.isbn = map[string]*catalog.Info{bare.ISBN: &bare}
		f.search = []catalog.Info{
			{Title: "Programming Pearls", Authors: []string{"Someone Else"}, CoverKey: "ol:1"},
			{Title: "More Programming Pearls", Authors: []string{"Jon Bentley"}, CoverKey: "ol:2"},
			{Title: "Programming Pearls", Authors: []string{"Jon Bentley"}, CoverKey: "ol:3", ISBN: "9780306406157"},
		}
	})
	r := h.do("GET", "/api/catalog/isbn/"+bare.ISBN, nil, c)
	in, _ := r.body["info"].(map[string]any)
	if r.code != 200 || in["coverKey"] != "ol:3" || in["isbn"] != bare.ISBN || in["publisher"] != "Pearson" {
		t.Errorf("only the cover should be borrowed: %d %v", r.code, r.body)
	}
	if q := h.cat.queries; q[len(q)-1] != "Programming Pearls Bentley" {
		t.Errorf("searched %q", q)
	}
	h.cat.set(func(f *fakeCatalog) { f.search, f.failFor = nil, "Programming" })
	if r := h.do("GET", "/api/catalog/isbn/"+bare.ISBN, nil, c); r.code != 200 {
		t.Errorf("no cover is no reason to fail: %d %v", r.code, r.body)
	}
}

// Filling in an imported book keeps the title it came with.
func TestFillInfoKeepsTheTitle(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": "Chaos: Making a New Science", "author": "James Gleick"}}, c).book()
	h.cat.set(func(f *fakeCatalog) {
		f.search = []catalog.Info{{Title: "chaos making a new science", Authors: []string{"james gleick"}, CoverKey: "ol:1", Source: "openlibrary", SourceID: "OL1M"}}
	})
	if err := h.svc.FillInfo(context.Background(), 1, int64(b["id"].(float64))); err != nil {
		t.Fatal(err)
	}
	if got := h.do("GET", "/api/books/"+idOf(b), nil, c).book(); got["title"] != "Chaos: Making a New Science" || got["coverKey"] != "ol:1" {
		t.Errorf("%v", got)
	}
}

// A catalog failing on the long title doesn't stop the short one, searched with one author.
func TestLookupGoesOnAfterAFailure(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	long := "Grit: Why Passion and Resilience – The New York Times Bestseller"
	r := h.do("POST", "/api/books", map[string]any{"manual": map[string]string{"title": long, "author": "Angela Duckworth and Someone"}}, c)
	h.cat.set(func(f *fakeCatalog) {
		f.queries, f.failFor = nil, long
		f.search = []catalog.Info{{Title: "Grit", Authors: []string{"Angela Duckworth"}, CoverKey: "ol:9", Source: "openlibrary", SourceID: "OL1M"}}
	})
	r = h.do("POST", "/api/books/"+idOf(r.book())+"/refresh", nil, c)
	if r.code != 200 || r.book()["coverKey"] != "ol:9" {
		t.Errorf("%d %v", r.code, r.body)
	}
	if q := h.cat.queries; q[len(q)-1] != "Grit Angela Duckworth" {
		t.Errorf("searched %q", q)
	}
}

func TestSameAuthor(t *testing.T) {
	for _, c := range []struct {
		authors []string
		kindle  string
		want    bool
	}{
		{[]string{"Cal Newport"}, "Cal Newport", true}, {[]string{"Cal Newport"}, "Newport, Cal", true},
		{[]string{"Neil Gaiman", "Terry Pratchett"}, "Terry Pratchett and Neil Gaiman", true},
		{[]string{"John Smith"}, "John Doe", false}, {nil, "John Doe", true}, {[]string{"John Smith"}, "", true},
	} {
		if got := SameAuthor(c.authors, c.kindle); got != c.want {
			t.Errorf("%v and %q: %v", c.authors, c.kindle, got)
		}
	}
}

func TestSameTitleWithSubtitle(t *testing.T) {
	if !SameTitle("Deep Work: Rules for Focused Success", "Deep Work") || !SameTitle("Dune", "Dune (Dune Chronicles Book 1)") {
		t.Error("a subtitle or series on one side should still match")
	}
	if SameTitle("Star Wars: Heir to the Empire", "Star Wars: Dark Force Rising") {
		t.Error("different subtitles are different books")
	}
}
