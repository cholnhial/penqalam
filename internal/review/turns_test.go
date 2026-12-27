package review

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// shelved adds a book of n highlights made so many days ago; kindle: by a Kindle import.
func (h *harness) shelved(c *http.Cookie, title string, n, daysAgo int, kindle bool) int {
	h.t.Helper()
	b := h.book(c, title)
	h.made(b, title, n, daysAgo, kindle)
	return b
}

func (h *harness) made(book int, about string, n, daysAgo int, kindle bool) {
	h.t.Helper()
	at := h.svc.now().AddDate(0, 0, -daysAgo).Unix()
	for i := range n {
		var id any
		engine := "openrouter"
		if kindle {
			id, engine = fmt.Sprintf("%d-%d-%d", book, at, i), "kindle"
		}
		if _, err := h.db.Exec(`INSERT INTO highlights (user_id, book_id, text, engine, kindle_id, created_at, updated_at)
			SELECT user_id, id, ?, ?, ?, ?, ? FROM books WHERE id = ?`, fmt.Sprintf("%s idea %d of day %d", about, i, at/86400), engine, id, at, at, book); err != nil {
			h.t.Fatal(err)
		}
	}
}

func titles(items []map[string]any) (out []string) {
	for _, it := range items {
		out = append(out, it["book"].(map[string]any)["title"].(string))
	}
	return out
}

func (h *harness) markAll(c *http.Cookie, m Mark) []string {
	h.t.Helper()
	items := h.session(c, "").list("items")
	for _, it := range items {
		expect(h.t, h.mark(c, it, m), 200, "")
	}
	return titles(items)
}

func (h *harness) reading(c *http.Cookie) (now []int) {
	h.t.Helper()
	for id, b := range h.shelf(c) {
		if b["reading"] == true {
			now = append(now, id)
		}
	}
	h.svc.jobs.Wait()
	return now
}

func TestCurrentBook(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	old, paper, kindle := h.shelved(c, "Old", 2, 20, false), h.shelved(c, "Paper", 2, 5, false), h.shelved(c, "Kindle", 2, 2, true)
	h.shelved(c, "Apart", 2, 1, false) // newest of all, but not in review
	h.review(c, old, paper, kindle)
	is := func(when string, want ...int) {
		t.Helper()
		if got := h.reading(c); !slices.Equal(got, want) {
			t.Fatalf("%s: reading %v, want %v", when, got, want)
		}
	}
	is("an import isn't reading", paper)
	h.made(kindle, "Kindle", 1, 0, true) // a sync two days later
	is("a later sync is", kindle)
	h.later(13 * 24 * time.Hour)
	is("13 days on", kindle)
	h.later(2 * 24 * time.Hour)
	is("nothing for two weeks")
	h.made(old, "Old", 1, 0, false)
	is("back to the old one", old)
}

func TestTwoNewFromTheCurrentBook(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	now, x, y := h.shelved(c, "Now", 8, 0, false), h.shelved(c, "X", 8, 30, true), h.shelved(c, "Y", 8, 40, true)
	h.review(c, now, x, y)
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Now", "X", "Now"}) {
		t.Fatalf("first day: %v", got)
	}
	// The split is the day's, however the session is broken up.
	h.mark(c, h.session(c, "").list("items")[0], GotIt)
	if got := titles(h.session(c, "").list("items")); len(got) != 2 || !slices.Contains(got, "Now") || !slices.Contains(got, "X") {
		t.Fatalf("after one: %v", got)
	}
	h.markAll(c, GotIt)
	h.later(24 * time.Hour)
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Now", "Y", "Now"}) {
		t.Fatalf("Y's turn: %v", got)
	}
}

func TestEitherSideFillsIn(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	now, x, y := h.shelved(c, "Now", 1, 0, false), h.shelved(c, "X", 8, 30, true), h.shelved(c, "Y", 8, 30, true)
	h.review(c, now, x, y)
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Now", "X", "Y"}) {
		t.Fatalf("little in the current book: %v", got)
	}
	h.review(c, x, y)
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"X", "Y", "X"}) {
		t.Fatalf("no current book: %v", got)
	}
	h.db.Exec(`UPDATE highlights SET created_at = ? WHERE book_id = ?`, h.svc.now().Unix(), now)
	h.made(now, "Now", 7, 0, false)
	h.review(c, now)
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Now", "Now", "Now"}) {
		t.Fatalf("only the current book: %v", got)
	}
}

func TestCurrentBookKeepsAPlace(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	now, x := h.shelved(c, "Now", 8, 0, false), h.shelved(c, "X", 8, 30, true)
	h.review(c, now, x)
	rows := h.count(`SELECT count(*) FROM review_ideas WHERE book_id = ?`, x)
	if rows < 6 {
		t.Fatalf("%d ideas of X", rows)
	}
	all := h.ideas()
	for i, id := range all {
		if h.count(`SELECT book_id FROM review_ideas WHERE id = ?`, id) == x {
			h.seen(id, 30+i)
		}
	}
	got := titles(h.session(c, "").list("items"))
	if !slices.Equal(got, []string{"X", "X", "X", "X", "Now"}) {
		t.Fatalf("six due: %v", got)
	}
	// Four due ones done: the last place is still the current book's.
	for _, it := range h.session(c, "").list("items")[:4] {
		h.mark(c, it, GotIt)
	}
	if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Now"}) {
		t.Fatalf("the last place: %v", got)
	}
}

func TestEveryBookGetsATurn(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	ids := []int{h.shelved(c, "Now", 40, 0, false)}
	scraps := h.book(c, "Scraps")
	h.made(scraps, "fragment", 12, 30, true) // nothing the AI keeps
	ids = append(ids, scraps)
	for i := range 8 {
		ids = append(ids, h.shelved(c, fmt.Sprintf("Book %d", i), 200-20*i, 30, true))
	}
	h.review(c, ids...)
	heard := map[string]bool{}
	for range 9 {
		for _, title := range h.markAll(c, GotIt) {
			heard[title] = true
		}
		h.later(24 * time.Hour)
	}
	if len(heard) != 9 {
		t.Fatalf("heard from %v in 9 days", heard)
	}
}

func TestPreparesInTurn(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	var ids []int
	ids = append(ids, h.shelved(c, "Now", 60, 0, false))
	for i := range 9 {
		ids = append(ids, h.shelved(c, fmt.Sprintf("Book %d", i), 60, 30, true))
	}
	h.review(c, ids...)
	h.look()
	h.look()
	books := map[string]int{}
	h.ai.mu.Lock()
	for _, q := range h.ai.asked {
		p := passagesOf(t, q)
		books[strings.SplitN(p[0].Text, " idea", 2)[0]] = len(p)
	}
	h.ai.mu.Unlock()
	if n := h.ai.count("ideas"); n != 4 || books["Now"] != 20 || books["Book 0"] != 10 || books["Book 1"] != 10 || books["Book 2"] != 10 {
		t.Fatalf("%d calls: %v", n, books)
	}
}

// Half a year of a library like a real one: ten books, two thousand highlights, one being read.
func TestHalfAYear(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	h := newHarness(t)
	c := h.signIn("a@example.com")
	ids := []int{h.shelved(c, "Now", 20, 0, false)}
	for i := range 9 {
		ids = append(ids, h.shelved(c, fmt.Sprintf("Book %d", i), 200, 30, true))
	}
	h.review(c, ids...)
	fresh, last, calls, late := map[string]int{}, map[string]int{}, 0, 0
	for day := range 180 {
		before := h.ai.count("ideas")
		h.made(ids[0], "Now", 3, 0, false)
		items := h.session(c, "").list("items")
		n := 0
		for i, it := range items {
			if h.count(`SELECT card = '' FROM review_ideas WHERE id = ?`, int64(it["ideaId"].(float64))) == 1 {
				n++
				fresh[titles(items)[i]]++
				last[titles(items)[i]] = day
			}
			m := GotIt
			if (day+i)%8 == 0 {
				m = Missed
			}
			expect(t, h.mark(c, it, m), 200, "")
		}
		if n > 3 || len(items) > 5 {
			t.Fatalf("day %d: %d questions, %d new", day, len(items), n)
		}
		calls = max(calls, h.ai.count("ideas")-before)
		late = max(late, h.count(`SELECT count(*) FROM review_ideas WHERE due_at > 0 AND due_at < ?`, h.svc.now().AddDate(0, 0, -3).Unix()))
		h.later(24 * time.Hour)
	}
	total := 0
	for _, n := range fresh {
		total += n
	}
	t.Logf("%d new ideas by book %v; at most %d over 3 days late; at most %d AI calls to prepare in a day, %d in all", total, fresh, late, calls, h.ai.count("ideas"))
	if late > 3 {
		t.Errorf("up to %d ideas were over 3 days late", late)
	}
	if share := float64(fresh["Now"]) / float64(total); share < 0.55 || share > 0.75 {
		t.Errorf("the current book had %.0f%% of new ideas, want about two in three", 100*share)
	}
	for _, b := range titlesOf(9) {
		if last[b] < 120 {
			t.Errorf("%s was last given a new idea on day %d of 180", b, last[b])
		}
	}
	if calls > dailyBatches {
		t.Errorf("%d AI calls in a day", calls)
	}
}

func titlesOf(n int) (out []string) {
	for i := range n {
		out = append(out, fmt.Sprintf("Book %d", i))
	}
	return out
}

// After a long time away, what's due comes before anything new.
func TestNoPlaceKeptWhileFarBehind(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.shelved(c, "Due", 18, 1, false)) // being read, so prepared all at once
	h.look()
	for i, id := range h.ideas() {
		h.seen(id, 30+i)
	}
	h.review(c, append([]int{h.shelved(c, "Now", 8, 0, false)}, 1)...)
	for left := 5; left > 0; left-- {
		items := h.session(c, "").list("items")
		if got := titles(items); len(got) != left || slices.Contains(got, "Now") {
			t.Fatalf("%d left today: %v", left, got)
		}
		h.mark(c, items[0], GotIt)
	}
}

// One sync brings several Kindle books. The one read is the last highlighted, by Amazon's date,
// else the one with most that's new, not the last to arrive.
func TestCurrentBookAfterOneSync(t *testing.T) {
	for _, tc := range []struct{ name, much, little, want string }{
		{"dated", "Saturday January 2, 2027", "Sunday January 3, 2027", "Little"},
		{"same day", "Sunday January 3, 2027", "Sunday January 3, 2027", "Much"},
		{"dates we can't read", "gisteren", "vandaag", "Much"},
	} {
		h := newHarness(t)
		c := h.signIn("a@example.com")
		much, little := h.shelved(c, "Much", 2, 30, true), h.shelved(c, "Little", 2, 30, true)
		h.made(much, "Much", 9, 0, true)
		h.later(2 * time.Second)
		h.made(little, "Little", 1, 0, true)
		for id, day := range map[int]string{much: tc.much, little: tc.little} {
			h.db.Exec(`UPDATE books SET kindle_asin = 'B' || id WHERE id = ?`, id)
			h.db.Exec(`INSERT INTO kindle_books (user_id, asin, annotated, seen_at, read_at) VALUES (1, 'B' || ?, ?, 1, 1)`, id, day)
		}
		h.review(c, much, little)
		want := map[string]int{"Much": much, "Little": little}[tc.want]
		if got := h.reading(c); !slices.Equal(got, []int{want}) {
			t.Errorf("%s: reading %v, want %s (%d)", tc.name, got, tc.want, want)
		}
	}
}

// A highlight or two at a time isn't worth an AI call while the book has something ready.
func TestPreparesInWorthwhileBatches(t *testing.T) {
	for _, tc := range []struct {
		ready, unmade int
		want          int64
	}{{4, 9, 0}, {3, 4, 0}, {3, 5, 1}, {0, 1, 1}, {0, 0, 0}} {
		turn := turns{current: 1, others: []int64{2}}
		if got := turn.next(map[int64]int{1: tc.ready, 2: 9}, map[int64]int{1: tc.unmade, 2: 9}); got != tc.want {
			t.Errorf("%d ready, %d unmade: prepares book %d, want %d", tc.ready, tc.unmade, got, tc.want)
		}
	}
}

// With more due than a day holds, the place kept for a new idea is another book's every third time.
func TestKeptPlaceTakesTurns(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	due := h.shelved(c, "Due", 6, 30, true)
	h.review(c, due)
	known := h.ideas()
	h.review(c, due, h.shelved(c, "Now", 12, 0, false), h.shelved(c, "X", 8, 30, true), h.shelved(c, "Y", 8, 40, true))
	h.look()
	h.look()
	var kept []string
	for range 7 {
		for i, id := range known {
			h.seen(id, 30+i)
		}
		h.db.Exec(`UPDATE review_books SET added_at = added_at + 1 WHERE book_id = ?`, due) // its turn comes last
		items := h.session(c, "").list("items")
		got := titles(items)
		if len(got) != 5 || !slices.Equal(got[:4], []string{"Due", "Due", "Due", "Due"}) {
			t.Fatalf("after %v: %v", kept, got)
		}
		kept = append(kept, got[4])
		h.mark(c, items[4], GotIt) // answered first: the rest of the day is what's due
		if got := titles(h.session(c, "").list("items")); !slices.Equal(got, []string{"Due", "Due", "Due", "Due"}) {
			t.Fatalf("a second place was kept the same day: %v", got)
		}
		h.later(24 * time.Hour)
	}
	if want := []string{"Now", "Now", "X", "Now", "Now", "Y", "Now"}; !slices.Equal(kept, want) {
		t.Fatalf("kept for %v, want %v", kept, want)
	}
}
