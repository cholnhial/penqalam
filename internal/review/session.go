package review

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

const (
	dailyQuestions = 5
	dailyNew       = 3                  // of them, at most, about ideas never asked about; see turns
	farBehind      = 2 * dailyQuestions // with more due in a day than this, no place is kept for a new idea
)

type item struct {
	QuestionID int64    `json:"questionId"`
	IdeaID     int64    `json:"ideaId"`
	Kind       Kind     `json:"kind"`
	Question   string   `json:"question"`
	Hint       string   `json:"hint"` // the passage with its key words hidden; "" = none
	Passage    string   `json:"passage"`
	Note       string   `json:"note"`
	Points     []string `json:"points"` // what a good answer to this question has; none for later questions, which ask something else
	PageNumber string   `json:"pageNumber"`
	Book       itemBook `json:"book"`
}

type itemBook struct {
	ID      int64    `json:"id"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
}

func toItems(list []*question) []item {
	out := []item{}
	for _, q := range list {
		points := []string{}
		if q.kind == Recall {
			points = append(points, q.points...)
		}
		authors := q.authors
		if authors == nil {
			authors = []string{}
		}
		out = append(out, item{QuestionID: q.id, IdeaID: q.ideaID, Kind: q.kind, Question: q.text, Hint: hint(q.passage, q.hide),
			Passage: q.passage, Note: q.note, Points: points, PageNumber: q.page, Book: itemBook{ID: q.bookID, Title: q.title, Authors: authors}})
	}
	return out
}

type session struct {
	Items     []item `json:"items"`
	Retry     []item `json:"retry"` // missed today, to try once more at the end
	DoneToday int    `json:"doneToday"`
	NewLeft   int    `json:"newLeft"` // new ideas today still has room for, ready or not
	Preparing bool   `json:"preparing"`
	Failed    bool   `json:"failed"` // ideas couldn't be prepared a moment ago
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	s.prepareIfNeeded(r.Context(), u.ID)
	preparing := s.preparing(u.ID)
	out, err := s.today(r.Context(), u.ID, r.URL.Query().Get("more") == "1", s.now())
	if err != nil {
		httpx.Internal(w, "review: session", err)
		return
	}
	out.Preparing, out.Failed = preparing, s.failed(u.ID)
	httpx.JSON(w, http.StatusOK, out)
}

// day is when the reader's day around now starts and ends.
func (s *Service) day(ctx context.Context, userID int64, now time.Time) (start, end time.Time, err error) {
	zone, err := s.store.zone(ctx, userID)
	start, end = dayBounds(now, zone)
	return start, end, err
}

// today is what's left to ask today: ideas that are due, those forgotten in practice and then
// the most faded first, then new ones in
// the space that's left, one of which is kept (see keeps) unless the reader is far behind. However long the reader was
// away, it is never more than a day's worth.
// more: another round, for a reader who has done today's. now can be later than it is, to see what
// a day will ask.
func (s *Service) today(ctx context.Context, userID int64, more bool, now time.Time) (*session, error) {
	start, end, err := s.day(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	done, asked, err := s.store.done(ctx, userID, start)
	if err != nil {
		return nil, err
	}
	turn, err := s.store.turns(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	if err := s.store.lend(ctx, userID, &turn, start); err != nil {
		return nil, err
	}
	fresh, repeats := dailyNew, done // new ideas left today, and due ones done
	for _, n := range asked {
		fresh, repeats = fresh-n, repeats-n
	}
	open, err := s.store.open(ctx, userID, start, end)
	if err != nil {
		return nil, err
	}
	retry, err := s.store.toRetry(ctx, userID, start)
	if err != nil {
		return nil, err
	}
	room := max(dailyQuestions-done, 0)
	if more {
		room = dailyQuestions
	}
	var due, unasked []*question
	chance := map[int64]float64{}
	for _, q := range open {
		if q.card == "" {
			unasked = append(unasked, q)
			continue
		}
		var card fsrs.Card
		if err := json.Unmarshal([]byte(q.card), &card); err != nil {
			return nil, err
		}
		chance[q.id] = fade(card, now)
		if q.dueAt < card.Due.Unix() { // forgotten in practice, and brought forward
			chance[q.id] = 0
		}
		due = append(due, q)
	}
	slices.SortStableFunc(due, func(a, b *question) int { return cmp.Compare(chance[a.id], chance[b.id]) })
	keep := 0
	if room > 0 && fresh > 0 && repeats+len(due) <= farBehind && turn.keeps(unasked, asked) {
		keep = 1
	}
	due = mix(due[:min(len(due), room-keep)])
	unasked = mix(turn.pick(unasked, asked, min(room-len(due), fresh)))
	return &session{Items: toItems(append(due, unasked...)), Retry: toItems(retry), DoneToday: done,
		NewLeft: max(min(dailyQuestions-done, fresh), 0)}, nil
}

// mix reorders questions as little as it can so that two in a row are from different books.
func mix(list []*question) []*question {
	left, out := slices.Clone(list), []*question{}
	for len(left) > 0 {
		i := 0
		if len(out) > 0 {
			last := out[len(out)-1].bookID
			i = max(slices.IndexFunc(left, func(q *question) bool { return q.bookID != last }), 0)
		}
		out = append(out, left[i])
		left = slices.Delete(left, i, i+1)
	}
	return out
}
