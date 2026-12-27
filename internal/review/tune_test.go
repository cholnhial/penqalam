package review

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

// repeats is n repeat reviews by a reader whose memories last holds times the standard, each
// asked when their own schedule says.
func repeats(t *testing.T, n int, holds float64, seed uint64) (out []repeat) {
	rnd := rand.New(rand.NewPCG(seed, 1))
	for len(out) < n {
		at := monday
		card := mustNext(t, fsrs.NewCard(at), GotIt, at)
		for range 5 {
			days := card.Due.Sub(at).Hours() / 24
			r := repeat{days: days, stability: card.Stability, remembered: rnd.Float64() < scheduler.ForgettingCurve(days, card.Stability*holds)}
			out = append(out, r)
			m := GotIt
			if !r.remembered {
				m = Missed
			}
			at = card.Due
			card = mustNext(t, card, m, at)
		}
	}
	return out[:n]
}

func TestTuneFindsTheReader(t *testing.T) {
	mean := func(n int, holds float64) (sum float64) {
		for seed := range uint64(40) {
			sum += holdsFor(repeats(t, n, holds, seed)) / 40
		}
		return sum
	}
	fast, same, slow := mean(400, 0.65), mean(400, 1), mean(400, 1.5)
	t.Logf("400 reviews: 0.65 → %.2f, 1 → %.2f, 1.5 → %.2f", fast, same, slow)
	if fast > 0.85 || math.Abs(same-1) > 0.08 || slow < 1.15 {
		t.Error("on the wrong side of the standard, or too near it")
	}
	if early := mean(100, 0.65); early <= fast || early >= 1 {
		t.Errorf("after 100 reviews %.2f, after 400 %.2f: it should move gradually", early, fast)
	}
}

func TestTuneLimits(t *testing.T) {
	list := func(n int, remembered bool) (out []repeat) {
		for range n {
			out = append(out, repeat{days: 10, stability: 10, remembered: remembered})
		}
		return out
	}
	for _, tc := range []struct {
		n          int
		remembered bool
		want       float64
	}{{0, true, 1}, {99, false, 1}, {99, true, 1}, {3000, false, fastest}, {3000, true, slowest}} {
		if got := holdsFor(list(tc.n, tc.remembered)); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%d, remembered %v: %v, want %v", tc.n, tc.remembered, got, tc.want)
		}
	}
	// Missed the day it was learned: one surprise, not a verdict.
	odd := append(repeats(t, 200, 1, 3), repeat{days: 0, stability: 50})
	if got, before := holdsFor(odd), holdsFor(odd[:200]); math.IsNaN(got) || before-got > 0.1 {
		t.Errorf("one odd miss moved it from %v to %v", before, got)
	}
}

func TestStretch(t *testing.T) {
	first := mustNext(t, fsrs.NewCard(monday), GotIt, monday)
	at := first.Due
	known := mustNext(t, first, GotIt, at)
	gap := days(at, known.Due)
	for _, by := range []float64{fastest, 1, slowest} {
		got := stretch(known, GotIt, at, by)
		if want := math.Round(gap * by); days(at, got.Due) != want || got.ScheduledDays != uint64(want) {
			t.Errorf("by %v: %v days, ScheduledDays %d, want %v", by, days(at, got.Due), got.ScheduledDays, want)
		}
		if got.Stability != known.Stability || got.Difficulty != known.Difficulty {
			t.Errorf("by %v: it should change when to ask, not the memory", by)
		}
	}
	missed := mustNext(t, fsrs.NewCard(monday), Missed, monday)
	for _, by := range []float64{fastest, slowest} {
		if got := days(monday, stretch(missed, Missed, monday, by).Due); got != 1 {
			t.Errorf("missed, by %v: back in %v days, want 1", by, got)
		}
	}
}

// missedBefore gives a reader n repeat reviews, all missed, on their first idea.
func (h *harness) missedBefore(user, n int) {
	h.t.Helper()
	at := h.svc.now().AddDate(0, 0, -40)
	card := fsrs.Card{State: fsrs.Review, Stability: 10, Difficulty: 5, LastReview: at.AddDate(0, 0, -10)}
	idea := h.count(`SELECT min(id) FROM review_ideas WHERE user_id = ?`, user)
	for range n {
		if _, err := h.db.Exec(`INSERT INTO review_questions (idea_id, kind, text, created_at) VALUES (?, 'recall', 'Old?', 1)`, idea); err != nil {
			h.t.Fatal(err)
		}
		if _, err := h.db.Exec(`INSERT INTO review_marks (user_id, idea_id, question_id, mark, card_before, created_at)
			VALUES (?, ?, (SELECT max(id) FROM review_questions), 'missed', ?, ?)`, user, idea, toJSON(card), at.Unix()); err != nil {
			h.t.Fatal(err)
		}
	}
}

func TestMarksUseTheReadersOwnPace(t *testing.T) {
	gap := func(before, others int, marks ...Mark) float64 {
		h := newHarness(t)
		c := h.signIn("a@example.com")
		h.review(c, h.book(c, "Bees", passages(2, "bees")...))
		b := h.signIn("b@example.com")
		h.review(b, h.book(b, "Ants", passages(1, "ants")...))
		h.look()
		h.missedBefore(1, before)
		h.missedBefore(2, others)
		first := h.count(`SELECT min(id) FROM review_ideas WHERE user_id = 1`)
		for _, it := range h.session(c, "").list("items") {
			if it["ideaId"] == float64(first) {
				continue
			}
			for _, m := range marks {
				expect(t, h.mark(c, it, m), 200, "")
			}
			due := h.count(`SELECT due_at FROM review_ideas WHERE id = ?`, it["ideaId"])
			return days(h.svc.now(), time.Unix(int64(due), 0))
		}
		t.Fatal("nothing to mark")
		return 0
	}
	if got := gap(99, 200, GotIt); got != 3 {
		t.Errorf("before 100 repeat reviews, or from somebody else's: %v days, want 3", got)
	}
	if got := gap(100, 0, GotIt); got != 2 {
		t.Errorf("forgets fast: %v days, want 2", got)
	}
	if got := gap(100, 0, Missed, GotIt); got != 2 {
		t.Errorf("a corrected mark: %v days, want 2", got)
	}
}

// The number follows a reader who changes: only the latest reviews count.
func TestTuneUsesTheLatest(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", passages(1, "bees")...))
	h.missedBefore(1, tuneLatest)
	h.db.Exec(`UPDATE review_marks SET mark = 'got_it', created_at = created_at + 60`)
	h.missedBefore(1, 50) // written later, but older
	h.db.Exec(`UPDATE review_marks SET created_at = created_at - 60 WHERE mark = 'missed'`)
	tx, err := h.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	past, err := repeatsOf(t.Context(), tx, 1)
	if err != nil || len(past) != tuneLatest {
		t.Fatalf("%d reviews, %v", len(past), err)
	}
	for _, r := range past {
		if !r.remembered {
			t.Fatal("an older review was counted")
		}
	}
}
