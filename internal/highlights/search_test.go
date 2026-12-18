package highlights

import (
	"net/url"
	"strings"
	"testing"
)

func found(t *testing.T, r resp) []string {
	t.Helper()
	expect(t, r, 200, "")
	var out []string
	for _, x := range r.body["results"].([]any) {
		out = append(out, x.(map[string]any)["text"].(string))
	}
	return out
}

func TestSearch(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	mind := h.book(c, "The Righteous Mind")
	other := h.book(c, "Thinking, Fast and Slow")
	add := func(book, text, page string) string {
		return idOf(h.do("POST", "/api/books/"+book+"/highlights", map[string]string{"text": text, "pageNumber": page}, c))
	}
	add(mind, "“shall certainly roast them at a Fire;", "164")
	hume := add(mind, "There’s nothing transcendental about them.", "135")
	add(other, "Nothing in life is as important as you think it is.", "402")
	h.do("PATCH", "/api/highlights/"+hume, map[string]string{"note": "Hume on morals"}, c)

	get := func(q string) []string {
		t.Helper()
		return found(t, h.do("GET", "/api/highlights/search?q="+url.QueryEscape(q), nil, c))
	}
	cases := []struct {
		q    string
		want string
	}{
		{"roast", "“shall certainly roast them at a Fire;"},
		{"ROAST fire", "“shall certainly roast them at a Fire;"},
		{`"shall certainly`, "“shall certainly roast them at a Fire;"}, // straight quote finds a curly one
		{"there's", "There’s nothing transcendental about them."},
		{"hume", "There’s nothing transcendental about them."},                                                        // the note
		{"nothing righteous", "There’s nothing transcendental about them."},                                           // the title
		{"slow nothing", "Nothing in life is as important as you think it is."},                                       // another title
		{"nothing", "Nothing in life is as important as you think it is.|There’s nothing transcendental about them."}, // newest first
		{"writer roast", "“shall certainly roast them at a Fire;"},                                                    // the author
		{"roast hume", ""},
		{"   ", ""},
	}
	for _, tc := range cases {
		if got := strings.Join(get(tc.q), "|"); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.q, got, tc.want)
		}
	}

	r := h.do("GET", "/api/highlights/search?q=roast", nil, c)
	res := r.body["results"].([]any)[0].(map[string]any)
	book := res["book"].(map[string]any)
	if book["title"] != "The Righteous Mind" || book["authors"].([]any)[0] != "A. Writer" || res["pageNumber"] != "164" || r.body["total"] != float64(1) {
		t.Fatalf("result: %v", r.body)
	}

	expect(t, h.do("GET", "/api/highlights/search?q="+strings.Repeat("a", maxQuery+1), nil, c), 400, "invalid")
	expect(t, h.do("GET", "/api/highlights/search?q=roast", nil, nil), 401, "unauthenticated")
}

func TestSearchKeptApart(t *testing.T) {
	h := newHarness(t)
	a := h.signIn("a@example.com")
	b := h.signIn("b@example.com")
	h.do("POST", "/api/books/"+h.book(a, "Mine")+"/highlights", map[string]string{"text": "a private thought"}, a)
	if got := found(t, h.do("GET", "/api/highlights/search?q=private", nil, b)); len(got) != 0 {
		t.Fatalf("b sees a's highlights: %v", got)
	}
	if got := found(t, h.do("GET", "/api/highlights/search?q=private", nil, a)); len(got) != 1 {
		t.Fatalf("a's own: %v", got)
	}
}

func TestSearchCap(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	book := h.book(c, "Long")
	for i := range maxResults + 5 {
		// Past the write limit, so straight into the store.
		if _, err := h.db.Exec(`INSERT INTO highlights (user_id, book_id, text, created_at, updated_at)
			SELECT user_id, id, ?, ?, ? FROM books WHERE id = ?`, "same words "+strings.Repeat("x", i), i, i, book); err != nil {
			t.Fatal(err)
		}
	}
	r := h.do("GET", "/api/highlights/search?q=same", nil, c)
	got := found(t, r)
	if len(got) != maxResults || r.body["total"] != float64(maxResults+5) || got[0] != "same words "+strings.Repeat("x", maxResults+4) {
		t.Fatalf("cap: %d results, total %v, first %q", len(got), r.body["total"], got[0])
	}
}
