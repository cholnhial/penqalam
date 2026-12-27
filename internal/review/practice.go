package review

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// Practice goes through every question of one book when the reader likes. It stays beside the
// schedule: counted as reviews, a sitting would fill the days ahead with one book, push back what
// is still fresh, and use up the day's questions. What's due today does count, as it's time for it.

// practiceAI is how many AI calls marking practice may take for a reader in a day (UTC), so there
// are always some left for the day's own questions. An answer takes one, or two when it's missed.
const practiceAI = 15

type practiceDay struct {
	day string
	n   int
}

type bookItem struct {
	item
	Counts  bool `json:"counts"`  // one of today's: answered and marked like any other
	Returns bool `json:"returns"` // practice, but forgetting it brings it back tomorrow
}

func (s *Service) handleBookSession(w http.ResponseWriter, r *http.Request) {
	out, err := s.bookSession(r.Context(), auth.UserFrom(r.Context()).ID, pathID(r))
	if err != nil {
		fail(w, "book session", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

// bookSession is every question of a book in review: today's, then ideas asked about before, then
// new ones, and last those already reviewed or practised today.
func (s *Service) bookSession(ctx context.Context, userID, bookID int64) ([]bookItem, error) {
	now := s.now()
	list, err := s.store.ofBook(ctx, userID, bookID)
	if err != nil {
		return nil, err
	}
	start, end, err := s.day(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	today, err := s.today(ctx, userID, false, now)
	if err != nil {
		return nil, err
	}
	chosen := map[int64]bool{}
	for _, it := range today.Items {
		chosen[it.QuestionID] = true
	}
	const (
		counts = iota
		seen
		fresh
		touched
	)
	group, chance, returns := map[int64]int{}, map[int64]float64{}, map[int64]bool{}
	for _, q := range list {
		var card fsrs.Card
		chance[q.id] = 1 // new: after any that fades
		if q.card != "" {
			if err := json.Unmarshal([]byte(q.card), &card); err != nil {
				return nil, err
			}
			chance[q.id] = fade(card, now)
		}
		switch {
		case chosen[q.id] || q.card != "" && q.dueAt < end.Unix() && card.LastReview.Before(start):
			group[q.id] = counts
		case q.practised >= start.Unix() || !card.LastReview.Before(start):
			group[q.id] = touched
		case q.card != "":
			group[q.id] = seen
		default:
			group[q.id] = fresh
		}
		returns[q.id] = group[q.id] != counts && q.card != "" && card.LastReview.Before(start)
	}
	slices.SortStableFunc(list, func(a, b *question) int {
		if c := cmp.Compare(group[a.id], group[b.id]); c != 0 || group[a.id] == counts {
			return cmp.Or(c, cmp.Compare(chance[a.id], chance[b.id]))
		}
		return cmp.Or(cmp.Compare(a.practised, b.practised), cmp.Compare(chance[a.id], chance[b.id]))
	})
	out := []bookItem{}
	for i, it := range toItems(list) {
		out = append(out, bookItem{it, group[list[i].id] == counts, returns[list[i].id]})
	}
	return out, nil
}

// handlePractice takes an answer to mark, or the reader's final mark. Only a final Missed changes
// the schedule, so the reader can first correct what the AI thought.
func (s *Service) handlePractice(w http.ResponseWriter, r *http.Request) {
	ctx, u := r.Context(), auth.UserFrom(r.Context())
	var in struct {
		Answer string `json:"answer"`
		Hinted bool   `json:"hinted"`
		Mark   Mark   `json:"mark"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	answer, ok := cleanAnswer(in.Answer)
	if !ok && !in.Mark.valid() {
		invalid(w, "Write an answer of up to 2,000 characters.")
		return
	}
	q, err := s.store.question(ctx, u.ID, pathID(r))
	if err == nil {
		err = s.store.inReview(ctx, u.ID, q)
	}
	if err != nil {
		fail(w, "practice", err)
		return
	}
	start, end, err := s.day(ctx, u.ID, s.now())
	if err != nil {
		fail(w, "practice", err)
		return
	}
	out := &marked{Mark: in.Mark}
	if !in.Mark.valid() {
		if !s.claimPractice(u.ID) {
			httpx.Error(w, http.StatusConflict, "review_limit", "Today’s practice marking is used up. Compare your answer with the passage and mark it yourself.")
			return
		}
		if out, err = s.judge(ctx, u.ID, q, answer, q.kind, q.kind); err != nil {
			s.unclaimPractice(u.ID)
			aiFailed(w, err)
			return
		}
		if out.calls > 1 { // the day's limit is of AI calls
			s.claimPractice(u.ID)
		}
		if in.Hinted && out.Mark == GotIt {
			out.Mark = Partly
		}
	}
	if err := s.store.practised(ctx, u.ID, q, in.Mark == Missed, s.now(), start, end); err != nil {
		fail(w, "practice", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"mark": out.Mark, "feedback": out.Feedback})
}

// claimPractice counts one of the day's marked answers before it's sent, or says there are none left.
func (s *Service) claimPractice(userID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, today := s.practice[userID], s.now().UTC().Format(time.DateOnly)
	if p.day != today {
		p = practiceDay{day: today}
	}
	if p.n >= practiceAI {
		return false
	}
	p.n++
	s.practice[userID] = p
	return true
}

// unclaimPractice gives one back that the AI couldn't mark.
func (s *Service) unclaimPractice(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.practice[userID]; p.n > 0 {
		p.n--
		s.practice[userID] = p
	}
}

// ofBook lists the newest question of each idea of a book in review, newest highlights first.
func (s store) ofBook(ctx context.Context, userID, bookID int64) ([]*question, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM review_books WHERE user_id = ? AND book_id = ?`, userID, bookID).Scan(&one)
	if err == nil && one == 0 {
		err = errNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.questions(ctx, `
		WHERE i.user_id = ? AND i.book_id = ? AND i.status = 'active'
			AND q.id = (SELECT max(id) FROM review_questions WHERE idea_id = i.id) AND q.rejected = 0
		ORDER BY h.created_at DESC, h.id DESC`, userID, bookID)
}

// practised notes that an idea was practised. One asked about before and now forgotten is a miss
// to the schedule too, and comes back tomorrow whatever gap that gives; it's no mark, so it isn't
// one of the day's. Once a day is enough: an idea already reviewed or missed today stays as it is.
func (s store) practised(ctx context.Context, userID int64, q *question, forgot bool, now, start, tomorrow time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var raw string // read again: it may have been reviewed while the AI was marking
	err = tx.QueryRowContext(ctx, `UPDATE review_ideas SET practised_at = ? WHERE id = ? AND user_id = ? RETURNING card`, now.Unix(), q.ideaID, userID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if forgot && raw != "" {
		var card fsrs.Card
		if err := json.Unmarshal([]byte(raw), &card); err != nil {
			return err
		}
		if card.LastReview.Before(start) {
			if card, err = next(card, Missed, now); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE review_ideas SET card = ?, due_at = ? WHERE id = ?`, toJSON(card), tomorrow.Unix(), q.ideaID); err != nil {
				return err
			}
		}
	}
	// They're here: reminders start afresh.
	if _, err := tx.ExecContext(ctx, `UPDATE review_settings SET ignored = 0 WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}
