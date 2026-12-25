package review

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

func (h *harness) session(c *http.Cookie, query string) resp {
	h.t.Helper()
	r := h.do("GET", "/api/review/session"+query, nil, c)
	expect(h.t, r, 200, "")
	h.svc.jobs.Wait()
	return r
}

// ideas lists the idea IDs, oldest highlight first.
func (h *harness) ideas() (ids []int64) {
	h.t.Helper()
	rows, err := h.db.Query(`SELECT id FROM review_ideas ORDER BY highlight_id`)
	if err != nil {
		h.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	return ids
}

// seen makes an idea one that was remembered once, so many days before now.
func (h *harness) seen(id int64, daysAgo int) {
	h.t.Helper()
	at := h.svc.now().AddDate(0, 0, -daysAgo)
	c := mustNext(h.t, fsrs.NewCard(at), GotIt, at)
	b, _ := json.Marshal(c)
	if _, err := h.db.Exec(`UPDATE review_ideas SET card = ?, due_at = ? WHERE id = ?`, string(b), c.Due.Unix(), id); err != nil {
		h.t.Fatal(err)
	}
}

func passages(n int, about string) (out []string) {
	for i := range n {
		out = append(out, fmt.Sprintf("Idea %d about %s", i, about))
	}
	return out
}

func ideaIDs(items []map[string]any) (ids []int64) {
	for _, it := range items {
		ids = append(ids, int64(it["ideaId"].(float64)))
	}
	return ids
}

func TestSessionItem(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", "Bees dance to share directions"))
	it := h.session(c, "").list("items")[0]
	book := it["book"].(map[string]any)
	if it["kind"] != "recall" || it["question"] != "What about Bees dance to share directions?" || it["passage"] != "Bees dance to share directions" ||
		it["hint"] != "[ … ] dance to share directions" || it["pageNumber"] != "7" || book["title"] != "Bees" || book["authors"].([]any)[0] != "A. Writer" {
		t.Fatalf("item: %v", it)
	}
}

func TestAMonthAwayIsFiveQuestions(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(12, "bees")...))
	for _, id := range h.ideas() {
		h.seen(id, 30)
	}
	if n := len(h.session(c, "").list("items")); n != 5 {
		t.Fatalf("%d questions", n)
	}
}

func TestMostFadedFirst(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(3, "bees")...))
	ids := h.ideas()
	h.seen(ids[0], 10)
	h.seen(ids[1], 40)
	h.seen(ids[2], 20)
	if got := ideaIDs(h.session(c, "").list("items")); !slices.Equal(got, []int64{ids[1], ids[2], ids[0]}) {
		t.Fatalf("order %v of %v", got, ids)
	}
}

func TestNotYetDueIsNotAsked(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", "Bees dance"))
	h.seen(h.ideas()[0], 0)
	if n := len(h.session(c, "").list("items")); n != 0 {
		t.Fatalf("%d questions", n)
	}
}

func TestNewOnesFillTheSpaceLeft(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(9, "bees")...))
	ids := h.ideas()
	// None due: three new ones, the newest highlights first.
	if got := ideaIDs(h.session(c, "").list("items")); !slices.Equal(got, []int64{ids[8], ids[7], ids[6]}) {
		t.Fatalf("new: %v of %v", got, ids)
	}
	for _, id := range ids[:4] {
		h.seen(id, 30)
	}
	got := ideaIDs(h.session(c, "").list("items"))
	if len(got) != 5 || got[4] != ids[8] {
		t.Fatalf("four due: %v of %v", got, ids)
	}
}

func (h *harness) mark(c *http.Cookie, it map[string]any, m Mark) resp {
	h.t.Helper()
	return h.do("POST", fmt.Sprintf("/api/review/questions/%v/mark", it["questionId"]), map[string]any{"mark": m}, c)
}

func TestThreeNewADay(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(9, "bees")...))
	for _, it := range h.session(c, "").list("items") {
		expect(t, h.mark(c, it, GotIt), 200, "")
	}
	if n, more := len(h.session(c, "").list("items")), len(h.session(c, "?more=1").list("items")); n != 0 || more != 0 {
		t.Fatalf("after three new: %d, and %d more", n, more)
	}
	h.later(24 * time.Hour)
	if n := len(h.session(c, "").list("items")); n != 3 {
		t.Fatalf("%d the next day", n)
	}
}

func TestFiveMore(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(12, "bees")...))
	for _, id := range h.ideas() {
		h.seen(id, 30)
	}
	for _, it := range h.session(c, "").list("items") {
		expect(t, h.mark(c, it, GotIt), 200, "")
	}
	if r := h.session(c, ""); len(r.list("items")) != 0 || r.body["doneToday"] != float64(5) {
		t.Fatalf("done: %v", r.body)
	}
	if n := len(h.session(c, "?more=1").list("items")); n != 5 {
		t.Fatalf("%d more", n)
	}
}

func TestBooksAreMixed(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	bees, ships := h.book(c, "Bees", passages(3, "bees")...), h.book(c, "Ships", passages(2, "ships")...)
	h.review(c, bees, ships)
	for i, id := range h.ideas() {
		h.seen(id, 60-i) // all of one book fade more than the other's
	}
	last, titles := "", []string{}
	for _, it := range h.session(c, "").list("items") {
		title := it["book"].(map[string]any)["title"].(string)
		titles = append(titles, title)
		if title == last {
			t.Fatalf("two in a row: %v", titles)
		}
		last = title
	}
	if len(titles) != 5 {
		t.Fatalf("asked %v", titles)
	}
}

func TestDoneTodayFollowsTheReadersZone(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.do("PUT", "/api/review/settings", map[string]string{"timeZone": "Australia/Sydney"}, c)
	h.review(c, h.book(c, "Bees", "Bees dance"))
	expect(t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
	if r := h.do("GET", "/api/review", nil, c); r.body["doneToday"] != float64(1) {
		t.Fatalf("20:00 in Sydney: %v", r.body)
	}
	h.later(5 * time.Hour) // still Monday in UTC, 01:00 on Tuesday in Sydney
	if r := h.do("GET", "/api/review", nil, c); r.body["doneToday"] != float64(0) {
		t.Fatalf("after midnight: %v", r.body)
	}
}

func TestDroppedAndRemovedBooksAreNotAsked(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", passages(2, "bees")...)
	h.review(c, b)
	path := fmt.Sprintf("/api/review/ideas/%d", h.ideas()[1])
	if r := h.do("PATCH", path, map[string]bool{"dropped": true}, c); r.code != 204 {
		t.Fatalf("drop: %d %v", r.code, r.body)
	}
	if n := len(h.session(c, "").list("items")); n != 1 {
		t.Fatalf("%d after dropping one", n)
	}
	if r := h.do("PATCH", path, map[string]bool{"dropped": false}, c); r.code != 204 {
		t.Fatalf("undo: %d %v", r.code, r.body)
	}
	if n := len(h.session(c, "").list("items")); n != 2 {
		t.Fatalf("%d after undo", n)
	}
	h.review(c)
	if r := h.session(c, ""); len(r.list("items")) != 0 {
		t.Fatalf("book out of review: %v", r.body)
	}
	h.review(c, b)
	if n := len(h.session(c, "").list("items")); n != 2 || h.ai.count("ideas") != 1 {
		t.Fatalf("back in review: %d, asked %d times", n, h.ai.count("ideas"))
	}
}
