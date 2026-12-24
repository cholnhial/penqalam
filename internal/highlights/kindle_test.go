package highlights

import (
	"strings"
	"testing"
)

// kindle marks a book as a Kindle one and gives it two highlights, as an import would.
func (h *harness) kindle(t *testing.T, book string) {
	t.Helper()
	for _, q := range []string{
		`UPDATE books SET kindle_asin = 'B01' WHERE id = ` + book,
		`INSERT INTO highlights (user_id, book_id, text, engine, location, kindle_id, created_at, updated_at)
			SELECT user_id, id, 'Later words', 'kindle', 2040, 'k2', 1, 1 FROM books WHERE id = ` + book,
		`INSERT INTO highlights (user_id, book_id, text, engine, location, kindle_id, created_at, updated_at)
			SELECT user_id, id, 'Early words', 'kindle', 35, 'k1', 1, 1 FROM books WHERE id = ` + book,
	} {
		if _, err := h.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

func (h *harness) count(t *testing.T, q string) (n int) {
	t.Helper()
	if err := h.db.QueryRow(q).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return
}

func TestLocations(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "Deep Work")
	h.kindle(t, book)

	list := h.do("GET", "/api/books/"+book+"/highlights", nil, c).body["highlights"].([]any)
	first := list[0].(map[string]any)
	if first["text"] != "Early words" || first["location"] != 35.0 {
		t.Fatalf("not in location order: %v", list)
	}
	if md := h.raw("/api/books/"+book+"/export?format=md", c).Body.String(); !strings.Contains(md, "> Early words\n\n— location 35\n") {
		t.Errorf("markdown: %s", md)
	}
	csv := h.raw("/api/books/"+book+"/export?format=csv", c).Body.String()
	if !strings.Contains(csv, ",created,location\r\n") || !strings.Contains(csv, ",1970-01-01,35\r\n") {
		t.Errorf("csv: %s", csv)
	}
	r := h.do("GET", "/api/highlights/search?q=early", nil, c)
	if r.body["results"].([]any)[0].(map[string]any)["location"] != 35.0 {
		t.Errorf("search: %v", r.body)
	}
}

func TestDeletedKindleItemsAreRemembered(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "Deep Work")
	h.kindle(t, book)
	plain := idOf(h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": "from paper"}, c))

	list := h.do("GET", "/api/books/"+book+"/highlights", nil, c).body["highlights"].([]any)
	for _, x := range list {
		if m := x.(map[string]any); m["text"] == "Early words" {
			expect(t, h.do("DELETE", "/api/highlights/"+idOf(resp{body: map[string]any{"highlight": m}}), nil, c), 204, "")
		}
	}
	expect(t, h.do("DELETE", "/api/highlights/"+plain, nil, c), 204, "")
	if n := h.count(t, `SELECT COUNT(*) FROM kindle_removed WHERE asin = 'B01' AND kindle_id = 'k1'`); n != 1 {
		t.Error("the deleted Kindle highlight isn't remembered")
	}
	expect(t, h.do("DELETE", "/api/books/"+book, nil, c), 204, "")
	if n := h.count(t, `SELECT COUNT(*) FROM kindle_removed WHERE asin = 'B01' AND kindle_id = ''`); n != 1 {
		t.Error("the deleted Kindle book isn't remembered")
	}
	if n := h.count(t, `SELECT COUNT(*) FROM kindle_removed`); n != 2 {
		t.Errorf("%d rows, want 2: a paper highlight needs none", n)
	}
	// Deleting the account takes these with it.
	if _, err := h.db.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, `SELECT COUNT(*) FROM kindle_removed`); n != 0 {
		t.Error("left behind after the account")
	}
}

// A photographed highlight without a page, made between two Kindle ones, doesn't upset their order.
func TestSortMixedWithoutPages(t *testing.T) {
	list := []Highlight{{ID: 1, Location: 500, CreatedAt: 1}, {ID: 2, CreatedAt: 2}, {ID: 3, Location: 100, CreatedAt: 3}}
	SortByPage(list)
	if list[0].ID != 2 || list[1].ID != 3 || list[2].ID != 1 {
		t.Errorf("%+v", list)
	}
}
