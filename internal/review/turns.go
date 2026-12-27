package review

import (
	"context"
	"slices"
	"time"
)

const (
	readingFor   = 14 * 24 * time.Hour // a book not highlighted for this long isn't being read
	newCurrent   = 2                   // of a day's dailyNew ideas, how many are from the current book
	readyCurrent = 4                   // unasked ideas to keep ready of the current book
	booksAhead   = 3                   // and books in turn to keep one ready for
)

// turns is which book gets the next new idea. The book being read comes first, as recalling what
// was read helps with what comes next; the others take turns, so none is forgotten.
type turns struct {
	current int64   // the book being read, 0 = none
	others  []int64 // the rest in review, the one longest without a new idea first
	lent    bool    // the day's first new idea is the others', as the last few were the current book's; see lend
}

// turns finds the reader's current book: the one in review with the newest highlight. A Kindle
// import gives a whole library the same time, so its highlights only count when they come at
// least a day after the book's first.
func (s store) turns(ctx context.Context, userID int64, now time.Time) (turns, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.book_id,
			COALESCE((SELECT max(h.created_at) FROM highlights h WHERE h.book_id = r.book_id AND (h.kindle_id IS NULL
				OR h.created_at >= 86400 + (SELECT min(k.created_at) FROM highlights k WHERE k.book_id = r.book_id AND k.kindle_id IS NOT NULL))), 0),
			COALESCE((SELECT max(m.created_at) FROM review_marks m JOIN review_ideas i ON i.id = m.idea_id
				WHERE i.book_id = r.book_id AND m.card_before = ''), 0) AS asked
		FROM review_books r WHERE r.user_id = ? ORDER BY asked, r.added_at, r.book_id`, userID)
	if err != nil {
		return turns{}, err
	}
	defer rows.Close()
	var t turns
	newest := now.Add(-readingFor).Unix()
	for rows.Next() {
		var book, read, asked int64
		if err := rows.Scan(&book, &read, &asked); err != nil {
			return turns{}, err
		}
		t.others = append(t.others, book)
		if read > newest {
			t.current, newest = book, read
		}
	}
	if i := slices.Index(t.others, t.current); i >= 0 {
		t.others = slices.Delete(t.others, i, i+1)
	}
	return t, rows.Err()
}

// lend gives the others the day's first new idea when the last newCurrent before start were all the
// current book's. On days with room for only one, they would otherwise never have any.
func (s store) lend(ctx context.Context, userID int64, t *turns, start time.Time) error {
	if t.current == 0 {
		return nil
	}
	return s.db.QueryRowContext(ctx, `SELECT count(*) = ? AND min(book_id) = ? AND max(book_id) = ? FROM (
		SELECT i.book_id FROM review_marks m JOIN review_ideas i ON i.id = m.idea_id
		WHERE m.user_id = ? AND m.card_before = '' AND m.created_at < ? ORDER BY m.created_at DESC, m.id DESC LIMIT ?)`,
		newCurrent, t.current, t.current, userID, start.Unix(), newCurrent).Scan(&t.lent)
}

// keeps says whether one of the day's places is kept for a new idea however many are due: one a
// day, for the current book or, when it's lent, the others.
func (t turns) keeps(unasked []*question, asked map[int64]int) bool {
	if t.current == 0 {
		return false
	}
	lent := t.lent && slices.ContainsFunc(unasked, func(q *question) bool { return q.bookID != t.current })
	for book, n := range asked {
		if n > 0 && (book == t.current || t.lent) {
			return false
		}
	}
	return lent || slices.ContainsFunc(unasked, func(q *question) bool { return q.bookID == t.current })
}

// inTurn orders the questions of the other books by turn: one from each book, then a second.
func (t turns) inTurn(list []*question) (out []*question) {
	of := map[int64][]*question{}
	for _, q := range list {
		of[q.bookID] = append(of[q.bookID], q)
	}
	for more := true; more; {
		more = false
		for _, b := range t.others {
			if len(of[b]) > 0 {
				out, of[b], more = append(out, of[b][0]), of[b][1:], true
			}
		}
	}
	return out
}

// pick chooses up to n of the unasked questions: newCurrent a day from the current book, the rest
// from the others in turn, and either side fills in for the other. asked counts today's new
// ideas by book.
func (t turns) pick(unasked []*question, asked map[int64]int, n int) []*question {
	var current []*question
	for _, q := range unasked {
		if q.bookID == t.current {
			current = append(current, q)
		}
	}
	others, fresh := t.inTurn(unasked), 0
	for _, k := range asked {
		fresh += k
	}
	mine, theirs := newCurrent-asked[t.current], dailyNew-newCurrent-(fresh-asked[t.current])
	var out []*question
	take := func(from *[]*question) bool {
		if len(*from) == 0 {
			return false
		}
		out, *from = append(out, (*from)[0]), (*from)[1:]
		return true
	}
	for len(out) < n {
		took := false
		if t.lent && len(out) == 0 && theirs > 0 && take(&others) {
			theirs, took = theirs-1, true
		}
		if mine > 0 && len(out) < n && take(&current) {
			mine, took = mine-1, true
		}
		if theirs > 0 && len(out) < n && take(&others) {
			theirs, took = theirs-1, true
		}
		if !took && !take(&current) && !take(&others) {
			break
		}
	}
	return out
}

// next is the book to prepare ideas of, 0 = none needs it. Enough should be ready of the current
// book, and one of each of the next books in turn; a book with nothing left to give is passed over.
func (t turns) next(ready, unmade map[int64]int) int64 {
	if t.current != 0 && ready[t.current] < readyCurrent && unmade[t.current] > 0 {
		return t.current
	}
	ahead, all := 0, 0
	for _, b := range t.others {
		if ahead < booksAhead && ready[b]+unmade[b] > 0 {
			if ahead++; ready[b] == 0 {
				return b
			}
		}
	}
	for _, n := range ready {
		all += n
	}
	if all < wantReady { // few books, or a reader who asks for more
		for _, b := range append([]int64{t.current}, t.others...) {
			if unmade[b] > 0 {
				return b
			}
		}
	}
	return 0
}
