package review

import (
	"time"
	_ "time/tzdata" // readers' time zones; the server may have none installed

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

// Mark is how well an idea was remembered.
type Mark string

const (
	Missed Mark = "missed"
	Partly Mark = "partly"
	GotIt  Mark = "got_it"
)

func (m Mark) valid() bool { return m == Missed || m == Partly || m == GotIt }

func (m Mark) rating() fsrs.Rating {
	switch m {
	case GotIt:
		return fsrs.Good
	case Partly:
		return fsrs.Hard
	default:
		return fsrs.Again
	}
}

// Kind is what a question asks for.
type Kind string

const (
	Recall  Kind = "recall"
	Explain Kind = "explain"
	Apply   Kind = "apply"
)

// kindAfter is the kind of question to ask of an idea remembered gotIt times: first recall it,
// then explain it, then use it.
func kindAfter(gotIt int) Kind {
	switch {
	case gotIt == 0:
		return Recall
	case gotIt < 3:
		return Explain
	default:
		return Apply
	}
}

// scheduler asks again when there's about a 90% chance an idea is still remembered: reviews
// should mostly succeed. Without short-term steps the shortest gap is a day.
var scheduler = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.RequestRetention = 0.90
	p.EnableShortTerm = false
	return fsrs.NewFSRS(p)
}()

// next is the idea's card after a mark.
func next(card fsrs.Card, m Mark, now time.Time) (fsrs.Card, error) {
	info, err := scheduler.Next(card, now, m.rating())
	return info.Card, err
}

// fade is the chance, 0 to 1, that the idea is still remembered.
func fade(card fsrs.Card, now time.Time) float64 {
	r, err := scheduler.Retrievability(card, now)
	if err != nil {
		return 0
	}
	return r
}

// location is the reader's time zone, or UTC when it isn't known.
func location(zone string) *time.Location {
	if zone == "Local" { // the server's own, not a zone a reader can be in
		return time.UTC
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}
	return loc
}

// dayBounds is when the reader's day around now starts and ends.
func dayBounds(now time.Time, zone string) (start, end time.Time) {
	loc := location(zone)
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc), time.Date(y, m, d+1, 0, 0, 0, 0, loc)
}
