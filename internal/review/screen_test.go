package review

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

func TestBooksMustBeGiven(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(3, "bees")...))
	for _, body := range []map[string]any{{}, {"bookIds": nil}} {
		expect(t, h.do("PUT", "/api/review/books", body, c), 400, "invalid")
		if n := h.count(`SELECT count(*) FROM review_books`); n != 1 {
			t.Fatalf("%v: %d books left in review", body, n)
		}
	}
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{}}, c), 200, "")
	if n := h.count(`SELECT count(*) FROM review_books`); n != 0 {
		t.Fatalf("%d books left in review", n)
	}
}

func TestSavingAgainWaitsOutAnOutage(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	a, b := h.book(c, "Bees", passages(3, "bees")...), h.book(c, "Ants", passages(3, "ants")...)
	h.ai.set(func(f *fakeAI) { f.err = fmt.Errorf("%w: couldn't reach OpenRouter", decode.ErrFailed) })
	h.review(c, a)
	h.review(c, a, b)
	h.review(c, b)
	if n := h.ai.count("ideas"); n != 1 {
		t.Fatalf("%d calls during an outage", n)
	}
	h.later(11 * time.Minute)
	h.review(c, a, b)
	if n := h.ai.count("ideas"); n != 2 {
		t.Fatalf("%d calls after the pause", n)
	}
}

func TestFailedIsSaid(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", passages(3, "bees")...)
	h.ai.set(func(f *fakeAI) { f.err = errors.New("no credit") })
	h.review(c, b)
	said := func(want bool) {
		t.Helper()
		for name, r := range map[string]resp{"overview": h.do("GET", "/api/review", nil, c), "books": h.review(c, b), "session": h.session(c, "")} {
			if r.body["failed"] != want {
				t.Fatalf("%s: failed = %v, want %v", name, r.body["failed"], want)
			}
		}
	}
	said(true)
	h.ai.set(func(f *fakeAI) { f.err = nil })
	h.later(11 * time.Minute)
	h.review(c, b)
	said(false)
}

// newLeft tells the screen whether waiting for ideas being prepared can bring questions today.
func TestNewLeftToday(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(12, "bees")...))
	want := func(n float64) {
		t.Helper()
		if got := h.session(c, "").body["newLeft"]; got != n {
			t.Fatalf("newLeft = %v, want %v", got, n)
		}
	}
	want(3)
	for left := 2; left >= 0; left-- {
		expect(t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
		want(float64(left))
	}
	h.later(24 * time.Hour) // five due ones answered leave no room, though no new one was asked
	for _, id := range h.ideas() {
		h.seen(id, 30)
	}
	for _, it := range h.session(c, "").list("items") {
		expect(t, h.mark(c, it, GotIt), 200, "")
	}
	want(0)
}

// The Library's card isn't "done" while second tries wait.
func TestOverviewCountsSecondTries(t *testing.T) {
	h, c, it := one(t)
	want := func(n float64) {
		t.Helper()
		if got := h.do("GET", "/api/review", nil, c).body["retry"]; got != n {
			t.Fatalf("retry = %v, want %v", got, n)
		}
	}
	want(0)
	h.mark(c, it, Missed)
	want(1)
	expect(t, h.retry(c, it, map[string]any{"mark": "partly"}), 200, "")
	want(0)
}
