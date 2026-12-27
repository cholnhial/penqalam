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
	dailyNew       = 3 // of them, at most, about ideas never asked about; see turns
)

type item struct {
	QuestionID int64    `json:"questionId"`
	IdeaID     int64    `json:"ideaId"`
	Kind       Kind     `json:"kind"`
	Question   string   `json:"question"`
	Hint       string   `json:"hint"` // the passage with its key words hidden; "" = none
	Passage    string   `json:"passage"`
	Note       string   `json:"note"`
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
		authors := q.authors
		if authors == nil {
			authors = []string{}
		}
		out = append(out, item{QuestionID: q.id, IdeaID: q.ideaID, Kind: q.kind, Question: q.text, Hint: hint(q.passage, q.hide),
			Passage: q.passage, Note: q.note, PageNumber: q.page, Book: itemBook{ID: q.bookID, Title: q.title, Authors: authors}})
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
	out, err := s.today(r.Context(), u.ID, r.URL.Query().Get("more") == "1")
	if err != nil {
		httpx.Internal(w, "review: session", err)
		return
	}
	out.Preparing, out.Failed = preparing, s.failed(u.ID)
	httpx.JSON(w, http.StatusOK, out)
}

// dayStart is when the reader's day began, and when it ends.
func (s *Service) day(ctx context.Context, userID int64) (start, end time.Time, err error) {
	zone, err := s.store.zone(ctx, userID)
	start, end = dayBounds(s.now(), zone)
	return start, end, err
}

// today is what's left to ask today: ideas that are due, the most faded first, then new ones in
// the space that's left, one of which is kept for the current book. However long the reader was away, it is never more than a day's worth.
// more: another round, for a reader who has done today's.
func (s *Service) today(ctx context.Context, userID int64, more bool) (*session, error) {
	start, end, err := s.day(ctx, userID)
	if err != nil {
		return nil, err
	}
	done, asked, err := s.store.done(ctx, userID, start)
	if err != nil {
		return nil, err
	}
	turn, err := s.store.turns(ctx, userID, s.now())
	if err != nil {
		return nil, err
	}
	fresh := dailyNew // new ideas left today
	for _, n := range asked {
		fresh -= n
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
		chance[q.id] = fade(card, s.now())
		due = append(due, q)
	}
	slices.SortStableFunc(due, func(a, b *question) int { return cmp.Compare(chance[a.id], chance[b.id]) })
	keep := 0
	if room > 0 && fresh > 0 && asked[turn.current] == 0 && slices.ContainsFunc(unasked, func(q *question) bool { return q.bookID == turn.current }) {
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
