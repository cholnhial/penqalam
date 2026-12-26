package review

import (
	"fmt"
	"net/http"
	"testing"
)

// shelf is GET /api/review/books, by book.
func (h *harness) shelf(c *http.Cookie) map[int]map[string]any {
	h.t.Helper()
	r := h.do("GET", "/api/review/books", nil, c)
	expect(h.t, r, 200, "")
	out := map[int]map[string]any{}
	for _, b := range r.list("books") {
		out[int(b["bookId"].(float64))] = b
	}
	return out
}

func wantBook(t *testing.T, got map[string]any, in bool, waiting, ready, ideas, holding, stopped int) {
	t.Helper()
	line := func(v ...any) string { return fmt.Sprint(v...) }
	g := line(got["inReview"], got["waiting"], got["ready"], got["ideas"], got["holding"], got["stopped"])
	if w := line(in, waiting, ready, ideas, holding, stopped); g != w {
		t.Fatalf("in review, waiting, ready, ideas, holding, stopped = %s, want %s", g, w)
	}
}

func TestShelfCounts(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	bees := h.book(c, "Bees", append(passages(5, "bees"), "a fragment")...)
	never := h.book(c, "Never", "Not in review")
	h.review(c, bees)
	wantBook(t, h.shelf(c)[bees], true, 0, 5, 0, 0, 0)
	if _, ok := h.shelf(c)[never]; ok {
		t.Fatal("a book never reviewed is listed")
	}
	// Holding starts at a gap of 21 days.
	ids := h.ideas()
	for i, days := range []int{20, 21, 300} {
		h.seen(ids[i], 1)
		h.db.Exec(`UPDATE review_ideas SET card = json_set(card, '$.ScheduledDays', ?) WHERE id = ?`, days, ids[i])
	}
	expect(t, h.do("PATCH", fmt.Sprintf("/api/review/ideas/%d", ids[2]), map[string]any{"dropped": true}, c), 204, "")
	wantBook(t, h.shelf(c)[bees], true, 0, 2, 2, 1, 1)
	h.review(c) // taken out: what was learned stays
	wantBook(t, h.shelf(c)[bees], false, 0, 2, 2, 1, 1)
	h.highlight(c, bees, "Added later")
	wantBook(t, h.shelf(c)[bees], false, 1, 2, 2, 1, 1)
}

func TestMissedStopsHolding(t *testing.T) {
	h, c, it := one(t)
	id := int64(it["ideaId"].(float64))
	h.seen(id, 60)
	h.db.Exec(`UPDATE review_ideas SET card = json_set(card, '$.ScheduledDays', 40) WHERE id = ?`, id)
	book := int(it["book"].(map[string]any)["id"].(float64))
	wantBook(t, h.shelf(c)[book], true, 0, 0, 1, 1, 0)
	expect(t, h.mark(c, it, Missed), 200, "")
	wantBook(t, h.shelf(c)[book], true, 0, 0, 1, 0, 0)
}

func TestStoppedIdeasCanComeBack(t *testing.T) {
	h, c, it := one(t)
	id := int64(it["ideaId"].(float64))
	book := int(it["book"].(map[string]any)["id"].(float64))
	path := fmt.Sprintf("/api/review/books/%d/stopped", book)
	h.seen(id, 30)
	var before, after string
	h.db.QueryRow(`SELECT card || due_at FROM review_ideas WHERE id = ?`, id).Scan(&before)
	expect(t, h.do("PATCH", fmt.Sprintf("/api/review/ideas/%d", id), map[string]any{"dropped": true}, c), 204, "")
	r := h.do("GET", path, nil, c)
	expect(t, r, 200, "")
	l := r.list("ideas")
	if len(l) != 1 || l[0]["ideaId"] != it["ideaId"] || l[0]["passage"] != it["passage"] || l[0]["pageNumber"] != it["pageNumber"] {
		t.Fatalf("stopped: %v", l)
	}
	other := h.signIn("b@example.com")
	expect(t, h.do("GET", path, nil, other), 404, "not_found")
	if n := len(h.shelf(other)); n != 0 {
		t.Fatalf("another reader sees %d books", n)
	}
	expect(t, h.do("PATCH", fmt.Sprintf("/api/review/ideas/%d", id), map[string]any{"dropped": false}, c), 204, "")
	h.db.QueryRow(`SELECT card || due_at FROM review_ideas WHERE id = ?`, id).Scan(&after)
	if before != after {
		t.Fatal("its schedule changed")
	}
	if n := len(h.do("GET", path, nil, c).list("ideas")); n != 0 {
		t.Fatalf("%d still stopped", n)
	}
}

// A book switched on while another is being prepared still gets its first ideas.
func TestBookAddedWhilePreparingIsPrepared(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	ants := h.book(c, "Ants", passages(2, "ants")...)
	bees := h.book(c, "Bees", passages(8, "bees")...)
	hold := make(chan struct{})
	h.ai.set(func(f *fakeAI) { f.hold = hold })
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{bees}}, c), 200, "")
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{bees, ants}}, c), 200, "")
	close(hold)
	h.svc.jobs.Wait()
	wantBook(t, h.shelf(c)[ants], true, 0, 2, 0, 0, 0)
	if n := h.ai.count("ideas"); n != 2 {
		t.Fatalf("asked %d times", n)
	}
}

// The first batch after adding a book is that book's, not more of a newer, longer one.
func TestAddedBookComesFirst(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	ants := h.book(c, "Ants", passages(2, "ants")...)
	bees := h.book(c, "Bees", passages(30, "bees")...)
	h.review(c, bees)
	h.review(c, bees, ants)
	wantBook(t, h.shelf(c)[ants], true, 0, 2, 0, 0, 0)
}
