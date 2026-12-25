package review

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

var monday = time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)

func mustNext(t *testing.T, c fsrs.Card, m Mark, now time.Time) fsrs.Card {
	t.Helper()
	c, err := next(c, m, now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func days(from, to time.Time) float64 { return to.Sub(from).Hours() / 24 }

func TestGotItGrowsTheGap(t *testing.T) {
	c, now, last := fsrs.NewCard(monday), monday, 0.0
	for i := range 4 {
		c = mustNext(t, c, GotIt, now)
		gap := days(now, c.Due)
		if gap <= last {
			t.Fatalf("review %d: gap %v after %v", i+1, gap, last)
		}
		now, last = c.Due, gap
	}
}

func TestMissedComesBackTomorrow(t *testing.T) {
	c := mustNext(t, fsrs.NewCard(monday), Missed, monday)
	if gap := days(monday, c.Due); gap != 1 {
		t.Fatalf("new: %v days", gap)
	}
	// And after it was known well.
	c = mustNext(t, mustNext(t, fsrs.NewCard(monday), GotIt, monday), GotIt, monday.AddDate(0, 0, 3))
	at := c.Due
	if gap := days(at, mustNext(t, c, Missed, at).Due); gap < 1 || gap > 3 {
		t.Fatalf("known, then missed: %v days", gap)
	}
}

func TestPartlyIsShorterThanGotIt(t *testing.T) {
	c := mustNext(t, fsrs.NewCard(monday), GotIt, monday)
	at := c.Due
	if p, g := mustNext(t, c, Partly, at).Due, mustNext(t, c, GotIt, at).Due; !p.Before(g) {
		t.Fatalf("partly %v, got it %v", p, g)
	}
}

func TestFade(t *testing.T) {
	c := mustNext(t, fsrs.NewCard(monday), GotIt, monday)
	early, due, late := fade(c, monday.Add(time.Hour)), fade(c, c.Due), fade(c, c.Due.AddDate(0, 1, 0))
	if !(early > due && due > late) || due < 0.85 || due > 0.95 {
		t.Fatalf("chance of recall: %v, %v when due, %v", early, due, late)
	}
}

func TestCardSurvivesJSON(t *testing.T) {
	c := mustNext(t, fsrs.NewCard(monday), GotIt, monday)
	b, _ := json.Marshal(c)
	var back fsrs.Card
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if a, b := mustNext(t, c, GotIt, c.Due), mustNext(t, back, GotIt, c.Due); !a.Due.Equal(b.Due) || a.Stability != b.Stability {
		t.Fatalf("%+v became %+v", a, b)
	}
}

func TestKindAfter(t *testing.T) {
	for n, want := range []Kind{Recall, Explain, Explain, Apply, Apply} {
		if got := kindAfter(n); got != want {
			t.Errorf("after %d: %s, want %s", n, got, want)
		}
	}
}

func TestDayBoundsAcrossClockChange(t *testing.T) {
	// Clocks go forward in Sydney on 4 October 2026.
	start, end := dayBounds(time.Date(2026, 10, 4, 3, 0, 0, 0, time.UTC), "Australia/Sydney")
	if end.Sub(start) != 23*time.Hour || start.UTC().Format(time.RFC3339) != "2026-10-03T14:00:00Z" {
		t.Fatalf("%v to %v", start, end)
	}
}

func TestBadZoneIsUTC(t *testing.T) {
	for _, zone := range []string{"", "Mars/Olympus", "Local"} {
		if start, _ := dayBounds(monday, zone); !start.Equal(time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("%q: %v", zone, start)
		}
	}
}
