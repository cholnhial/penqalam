package highlights

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (h *harness) raw(path string, c *http.Cookie) *httptest.ResponseRecorder {
	h.t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return rec
}

// exportBook makes a book with highlights out of page order, a two-paragraph passage, a
// two-line note, and a note that a spreadsheet would run as a formula.
func exportBook(t *testing.T, h *harness) (book string, ck *http.Cookie) {
	t.Helper()
	ck = h.signIn("a@example.com")
	book = h.book(ck, "The Righteous Mind")
	if _, err := h.db.Exec(`UPDATE books SET subtitle = ?, isbn = ?, authors = ? WHERE id = ?`,
		"Why Good People Are Divided by Politics and Religion", "9780307455772", `["Jonathan Haidt"]`, book); err != nil {
		t.Fatal(err)
	}
	add := func(text, page string) string {
		return idOf(h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": text, "pageNumber": page}, ck))
	}
	roast := add("“shall certainly roast them at a Fire;\n\nand as often as their skins are burnt through", "164")
	hume := add("There’s nothing transcendental about them.", "135")
	add("A passage without a page.", "")
	h.do("PATCH", "/api/highlights/"+hume, map[string]string{"note": "Hume\nreason is the slave of the passions"}, ck)
	h.do("PATCH", "/api/highlights/"+roast, map[string]string{"note": "=HYPERLINK(\"http://evil.example\")"}, ck)
	return book, ck
}

func TestExportBookMarkdown(t *testing.T) {
	h := newHarness(t)
	book, c := exportBook(t, h)
	rec := h.raw("/api/books/"+book+"/export?format=md", c)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	date := time.Now().UTC().Format("2 January 2006")
	want := `# The Righteous Mind

Why Good People Are Divided by Politics and Religion

*by Jonathan Haidt*

3 highlights · exported from Penqalam on ` + date + `

---

> There’s nothing transcendental about them.

— p. 135

Note: Hume  
reason is the slave of the passions

---

> “shall certainly roast them at a Fire;
>
> and as often as their skins are burnt through

— p. 164

Note: =HYPERLINK("http://evil.example")

---

> A passage without a page.
`
	if got := rec.Body.String(); got != want {
		t.Fatalf("markdown:\n%s\nwant:\n%s", got, want)
	}
	hd := rec.Header()
	if hd.Get("Content-Type") != "text/markdown; charset=utf-8" || hd.Get("Cache-Control") != "private, no-store" ||
		hd.Get("Content-Disposition") != `attachment; filename="the-righteous-mind-highlights.md"; filename*=UTF-8''the-righteous-mind-highlights.md` {
		t.Fatalf("headers: %v", hd)
	}
}

func TestExportBookCSV(t *testing.T) {
	h := newHarness(t)
	book, c := exportBook(t, h)
	rec := h.raw("/api/books/"+book+"/export?format=csv", c)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	day := time.Now().UTC().Format("2006-01-02")
	want := "\uFEFFbook,authors,isbn,page,highlight,note,created,location\r\n" +
		"The Righteous Mind,Jonathan Haidt,9780307455772,135,There’s nothing transcendental about them.,\"Hume\r\nreason is the slave of the passions\"," + day + ",\r\n" +
		"The Righteous Mind,Jonathan Haidt,9780307455772,164,\"“shall certainly roast them at a Fire;\r\n\r\nand as often as their skins are burnt through\",\"'=HYPERLINK(\"\"http://evil.example\"\")\"," + day + ",\r\n" +
		"The Righteous Mind,Jonathan Haidt,9780307455772,,A passage without a page.,," + day + ",\r\n"
	if got := rec.Body.String(); got != want {
		t.Fatalf("csv:\n%q\nwant:\n%q", got, want)
	}
	if rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `filename="the-righteous-mind-highlights.csv"`) {
		t.Fatalf("headers: %v", rec.Header())
	}
}

func TestExportAll(t *testing.T) {
	h := newHarness(t)
	_, cookie := exportBook(t, h)
	ck := h.signIn("b@example.com") // someone else's books never appear
	h.do("POST", "/api/books/"+h.book(ck, "Not Mine")+"/highlights", map[string]string{"text": "theirs"}, ck)

	// A second book of a's, sorted before the first, and one with no highlights (left out).
	second := h.book(cookie, "Arabic: الكتاب")
	h.book(cookie, "Empty")
	h.do("POST", "/api/books/"+second+"/highlights", map[string]string{"text": "قلم", "pageNumber": "xii"}, cookie)

	rec := h.raw("/api/export?format=md", cookie)
	body := rec.Body.String()
	date := time.Now().UTC().Format("2 January 2006")
	day := time.Now().UTC().Format("2006-01-02")
	if !strings.HasPrefix(body, "# Penqalam highlights\n\n2 books · 4 highlights · exported on "+date+"\n\n## Arabic: الكتاب\n\n*by A. Writer*\n\n1 highlight\n\n---\n\n> قلم\n\n— p. xii\n\n## The Righteous Mind\n") {
		t.Fatalf("all markdown:\n%s", body)
	}
	if strings.Contains(body, "theirs") || strings.Contains(body, "Empty") {
		t.Fatalf("leaked or empty book:\n%s", body)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="penqalam-highlights-`+day+`.md"; filename*=UTF-8''penqalam-highlights-`+day+`.md` {
		t.Fatalf("disposition: %s", got)
	}
	rec = h.raw("/api/export?format=csv", cookie)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(rec.Body.String(), "\uFEFF"))).ReadAll()
	if err != nil || len(rows) != 5 || strings.Join(rows[1], "|") != "Arabic: الكتاب|A. Writer||xii|قلم||"+day+"|" {
		t.Fatalf("all csv (%d rows, %v):\n%s", len(rows), err, rec.Body)
	}
}

func TestExportErrors(t *testing.T) {
	h := newHarness(t)
	book, c := exportBook(t, h)
	other := h.signIn("b@example.com")
	if rec := h.raw("/api/books/"+book+"/export", other); rec.Code != 404 {
		t.Fatalf("someone else's book: %d", rec.Code)
	}
	if rec := h.raw("/api/books/nope/export", c); rec.Code != 404 {
		t.Fatalf("bad id: %d", rec.Code)
	}
	if rec := h.raw("/api/books/"+book+"/export?format=pdf", c); rec.Code != 400 {
		t.Fatalf("bad format: %d", rec.Code)
	}
	if rec := h.raw("/api/books/"+book+"/export", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := h.raw("/api/export", nil); rec.Code != 401 {
		t.Fatalf("signed out, all: %d", rec.Code)
	}
	// No format means Markdown.
	if rec := h.raw("/api/books/"+book+"/export", c); rec.Code != 200 || rec.Header().Get("Content-Type") != "text/markdown; charset=utf-8" {
		t.Fatalf("default: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"The Righteous Mind":       "the-righteous-mind",
		"Thinking, Fast and Slow":  "thinking-fast-and-slow",
		"  --Café: “Notes”!  ":     "caf-notes",
		"الكتاب":                   "book",
		strings.Repeat("ab ", 100): strings.TrimSuffix(strings.Repeat("ab-", 27), "-"),
	} {
		if got := slug(in, "book"); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := slugOf("Arabic: الكتاب highlights", "x", false); got != "arabic-الكتاب-highlights" {
		t.Errorf("unicode slug: %q", got)
	}
}

func TestExportPageRange(t *testing.T) {
	got := string(exportMarkdown([]bookExport{{Book: bookInfo{Title: "B"}, Highlights: []Highlight{{Text: "x", PageNumber: "135–136"}}}}, false, time.Now()))
	if !strings.HasSuffix(got, "> x\n\n— pp. 135–136\n") {
		t.Fatalf("markdown:\n%s", got)
	}
}
