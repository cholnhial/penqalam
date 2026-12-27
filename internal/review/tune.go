package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

// The schedule assumes an average memory. tune.go fits it to the reader with one number: how long
// their memories last beside the average. FSRS can fit all of its 21, but from many hundreds of
// reviews; one is steady after far fewer.
const (
	tuneAfter  = 100  // repeat reviews before the reader's own number is used
	tuneLatest = 1000 // and the most looked at, so the number follows a reader who changes
	fastest    = 0.6  // the limits of the number
	slowest    = 1.6
	tuneDoubt  = 0.25 // how far from 1 (in its logarithm) readers are thought to be; keeps it near 1 while reviews are few
)

// repeat is a review of an idea that had been asked about before.
type repeat struct {
	days, stability float64 // since the last review; and how long FSRS thought it would last
	remembered      bool
}

// holdsFor is how long the reader's memories last beside the average (1): the number that best
// explains what they remembered and missed.
func holdsFor(list []repeat) float64 {
	if len(list) < tuneAfter {
		return 1
	}
	const steps = 100
	best, bestFit := 1.0, math.Inf(-1)
	for i := range steps + 1 {
		ln := math.Log(fastest) + float64(i)/steps*math.Log(slowest/fastest)
		by := math.Exp(ln)
		fit := -ln * ln / (2 * tuneDoubt * tuneDoubt)
		for _, r := range list {
			// Never certain, or one slip on a new idea would outweigh everything else.
			chance := min(max(scheduler.ForgettingCurve(r.days, r.stability*by), 0.02), 0.98)
			if !r.remembered {
				chance = 1 - chance
			}
			fit += math.Log(chance)
		}
		if fit > bestFit {
			best, bestFit = by, fit
		}
	}
	return best
}

// stretch moves a card's next review to suit the reader. What FSRS knows of the memory stays as it
// is, so the number can change later without anything to undo. A missed idea never waits longer.
func stretch(card fsrs.Card, m Mark, at time.Time, by float64) fsrs.Card {
	if m == Missed {
		by = min(by, 1)
	}
	if by == 1 {
		return card
	}
	days := min(max(math.Round(float64(card.ScheduledDays)*by), 1), scheduler.MaximumInterval)
	card.ScheduledDays = uint64(days)
	card.Due = at.Add(time.Duration(days) * 24 * time.Hour)
	return card
}

// repeatsOf gives the reader's latest repeat reviews, but for those that came after practice.
func repeatsOf(ctx context.Context, tx *sql.Tx, userID int64) ([]repeat, error) {
	rows, err := tx.QueryContext(ctx, `SELECT mark, card_before, created_at FROM review_marks
		WHERE user_id = ? AND card_before <> '' AND practised = 0 ORDER BY created_at DESC, id DESC LIMIT ?`, userID, tuneLatest)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []repeat
	for rows.Next() {
		var m Mark
		var before string
		var at int64
		if err := rows.Scan(&m, &before, &at); err != nil {
			return nil, err
		}
		var card fsrs.Card
		if err := json.Unmarshal([]byte(before), &card); err != nil {
			return nil, err
		}
		out = append(out, repeat{days: max(time.Unix(at, 0).Sub(card.LastReview).Hours()/24, 0), stability: card.Stability, remembered: m != Missed})
	}
	return out, rows.Err()
}
