package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

var (
	errNotFound = errors.New("review: not found")
	errAnswered = errors.New("review: already answered")
)

type store struct{ db *sql.DB }

func (s store) books(ctx context.Context, userID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT book_id FROM review_books WHERE user_id = ? ORDER BY added_at, book_id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// setBooks makes ids the books in review, and reports whether any is new. Ideas of a book taken
// out are kept, for when it comes back.
func (s store) setBooks(ctx context.Context, userID int64, ids []int64, now int64) (added bool, err error) {
	before, err := s.books(ctx, userID)
	if err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	for _, id := range before {
		if !slices.Contains(ids, id) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM review_books WHERE user_id = ? AND book_id = ?`, userID, id); err != nil {
				return false, err
			}
		}
	}
	for _, id := range ids {
		if slices.Contains(before, id) {
			continue
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM books WHERE id = ? AND user_id = ?`, id, userID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return false, errNotFound
		}
		if err != nil {
			return false, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO review_books (user_id, book_id, added_at) VALUES (?, ?, ?)`, userID, id, now); err != nil {
			return false, err
		}
		added = true
	}
	return added, tx.Commit()
}

func (s store) zone(ctx context.Context, userID int64) (string, error) {
	var z string
	err := s.db.QueryRowContext(ctx, `SELECT time_zone FROM review_settings WHERE user_id = ?`, userID).Scan(&z)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return z, err
}

// passage is a highlight in a book under review, with the idea made from it, if any.
type passage struct {
	highlightID, bookID int64
	text, note          string
	title, authors      string
	ideaID              int64
	status, hash        string
	asked               bool
	rejected            []string // questions the reader called bad
}

// passages lists the highlights of the reader's books in review, newest first.
func (s store) passages(ctx context.Context, userID int64) ([]passage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT h.id, h.book_id, h.text, h.note, b.title, b.authors,
			COALESCE(i.id, 0), COALESCE(i.status, ''), COALESCE(i.source_hash, ''), COALESCE(i.card, '') <> '',
			(SELECT json_group_array(q.text) FROM review_questions q WHERE q.idea_id = i.id AND q.rejected = 1)
		FROM review_books r
		JOIN books b ON b.id = r.book_id
		JOIN highlights h ON h.book_id = r.book_id
		LEFT JOIN review_ideas i ON i.highlight_id = h.id
		WHERE r.user_id = ? ORDER BY h.created_at DESC, h.id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []passage
	for rows.Next() {
		var p passage
		var rejected string
		if err := rows.Scan(&p.highlightID, &p.bookID, &p.text, &p.note, &p.title, &p.authors, &p.ideaID, &p.status, &p.hash, &p.asked, &rejected); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(rejected), &p.rejected)
		out = append(out, p)
	}
	return out, rows.Err()
}

// nearby gives the highlights around one in its book: by Kindle location, else as they were saved.
func (s store) nearby(ctx context.Context, highlightID int64) (nearby, error) {
	side := func(than, order string) (out []string, err error) {
		rows, err := s.db.QueryContext(ctx, `SELECT o.text FROM highlights h JOIN highlights o ON o.book_id = h.book_id
			WHERE h.id = ? AND (o.location, o.id) `+than+` (h.location, h.id)
			ORDER BY o.location `+order+`, o.id `+order+` LIMIT ?`, highlightID, nearbyCount)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var text string
			if err := rows.Scan(&text); err != nil {
				return nil, err
			}
			out = append(out, cut(text, nearbyText))
		}
		return out, rows.Err()
	}
	before, err := side("<", "DESC")
	if err != nil {
		return nearby{}, err
	}
	slices.Reverse(before) // as they stand in the book
	after, err := side(">", "ASC")
	return nearby{Before: before, After: after}, err
}

// prepared is what the AI made of a passage. question is ” when it was skipped.
type prepared struct {
	from         passage
	status, idea string
	points, hide []string
	question     string
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// savePrepared keeps the ideas. One made again after an edit keeps its card, so its schedule.
func (s store) savePrepared(ctx context.Context, userID int64, list []prepared, now int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range list {
		// An idea being learned outlives an edit the AI makes nothing of, with the question it has,
		// unless that is one to be replaced.
		if p.status == "skipped" && p.from.asked && !p.from.replacing() {
			if _, err := tx.ExecContext(ctx, `UPDATE review_ideas SET source_hash = ? WHERE id = ? AND user_id = ?`,
				sourceHash(p.from.text, p.from.note), p.from.ideaID, userID); err != nil {
				return err
			}
			continue
		}
		var id int64
		// The highlight may have been deleted meanwhile, or the idea dropped.
		err := tx.QueryRowContext(ctx, `
			INSERT INTO review_ideas (user_id, book_id, highlight_id, status, idea, points, hide, source_hash, created_at)
			SELECT user_id, book_id, id, ?, ?, ?, ?, ?, ? FROM highlights WHERE id = ? AND user_id = ?
			ON CONFLICT (highlight_id) DO UPDATE SET status = excluded.status, idea = excluded.idea,
				points = excluded.points, hide = excluded.hide, source_hash = excluded.source_hash
			WHERE status <> 'dropped'
			RETURNING id`,
			p.status, p.idea, toJSON(p.points), toJSON(p.hide), sourceHash(p.from.text, p.from.note), now, p.from.highlightID, userID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if p.question == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO review_questions (idea_id, kind, text, created_at) VALUES (?, ?, ?, ?)`,
			id, Recall, p.question, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s store) setDropped(ctx context.Context, userID, ideaID int64, dropped bool) error {
	status := "active"
	if dropped {
		status = "dropped"
	}
	res, err := s.db.ExecContext(ctx, `UPDATE review_ideas SET status = ? WHERE id = ? AND user_id = ? AND status <> 'skipped'`, status, ideaID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return nil
}

// question is a question with everything needed to ask and mark it.
type question struct {
	id, ideaID   int64
	highlightID  int64
	kind         Kind
	text         string
	card         string // the idea's, '' when never asked
	dueAt        int64
	practised    int64 // when the idea was last practised, 0 = never
	idea         string
	points, hide []string
	passage      string
	note, page   string
	bookID       int64
	title        string
	authors      []string
}

const selectQuestion = `
	SELECT q.id, q.kind, q.text, i.id, i.highlight_id, i.card, i.due_at, i.practised_at, i.idea, i.points, i.hide,
		h.text, h.note, h.page_number, b.id, b.title, b.authors
	FROM review_questions q
	JOIN review_ideas i ON i.id = q.idea_id
	JOIN highlights h ON h.id = i.highlight_id
	JOIN books b ON b.id = i.book_id `

func scanQuestion(row interface{ Scan(...any) error }) (*question, error) {
	var q question
	var points, hide, authors string
	err := row.Scan(&q.id, &q.kind, &q.text, &q.ideaID, &q.highlightID, &q.card, &q.dueAt, &q.practised, &q.idea, &points, &hide,
		&q.passage, &q.note, &q.page, &q.bookID, &q.title, &authors)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	for text, list := range map[string]*[]string{points: &q.points, hide: &q.hide, authors: &q.authors} {
		_ = json.Unmarshal([]byte(text), list)
	}
	return &q, nil
}

func (s store) question(ctx context.Context, userID, id int64) (*question, error) {
	return scanQuestion(s.db.QueryRowContext(ctx, selectQuestion+`WHERE q.id = ? AND i.user_id = ? AND q.rejected = 0`, id, userID))
}

// inReview returns errNotFound unless the question's book is still in review and its idea not
// dropped: only then may its passage go to the AI.
func (s store) inReview(ctx context.Context, userID int64, q *question) error {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM review_ideas i
		JOIN review_books r ON r.book_id = i.book_id AND r.user_id = i.user_id
		WHERE i.id = ? AND i.user_id = ? AND i.status = 'active'`, q.ideaID, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	return err
}

func (s store) questions(ctx context.Context, query string, args ...any) ([]*question, error) {
	rows, err := s.db.QueryContext(ctx, selectQuestion+query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*question
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// open lists the newest question of each idea that could be asked today: never asked, or due
// before end, and not marked since start, nor a new one practised since. Newest highlights first.
func (s store) open(ctx context.Context, userID int64, start, end time.Time) ([]*question, error) {
	return s.questions(ctx, `
		JOIN review_books r ON r.book_id = i.book_id AND r.user_id = i.user_id
		WHERE i.user_id = ? AND i.status = 'active' AND i.due_at < ?
			AND q.id = (SELECT max(id) FROM review_questions WHERE idea_id = i.id) AND q.rejected = 0
			AND NOT EXISTS (SELECT 1 FROM review_marks m WHERE m.idea_id = i.id AND m.created_at >= ?)
			AND NOT (i.card = '' AND i.practised_at >= ?)
		ORDER BY h.created_at DESC, h.id DESC`, userID, end.Unix(), start.Unix(), start.Unix())
}

// toRetry lists the questions missed since start and not tried again yet.
func (s store) toRetry(ctx context.Context, userID int64, start time.Time) ([]*question, error) {
	return s.questions(ctx, `
		JOIN review_marks m ON m.question_id = q.id
		JOIN review_books r ON r.book_id = i.book_id AND r.user_id = i.user_id
		WHERE i.user_id = ? AND i.status = 'active' AND m.mark = 'missed' AND m.retried_at = 0 AND m.created_at >= ?
		ORDER BY m.id`, userID, start.Unix())
}

// done counts the marks since start, and by book those of ideas asked about for the first time.
func (s store) done(ctx context.Context, userID int64, start time.Time) (all int, fresh map[int64]int, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.book_id, count(*), sum(m.card_before = '')
		FROM review_marks m JOIN review_ideas i ON i.id = m.idea_id
		WHERE m.user_id = ? AND m.created_at >= ? GROUP BY i.book_id`, userID, start.Unix())
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	fresh = map[int64]int{}
	for rows.Next() {
		var book int64
		var n, first int
		if err := rows.Scan(&book, &n, &first); err != nil {
			return 0, nil, err
		}
		all += n
		fresh[book] = first
	}
	return all, fresh, rows.Err()
}

func (s store) gotIt(ctx context.Context, ideaID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM review_marks WHERE idea_id = ? AND mark = 'got_it'`, ideaID).Scan(&n)
	return n, err
}

// moveCard schedules the idea from the card it had before the mark, at the reader's own pace.
func moveCard(ctx context.Context, tx *sql.Tx, userID, ideaID int64, before string, m Mark, at time.Time) error {
	card := fsrs.NewCard(at)
	if before != "" {
		if err := json.Unmarshal([]byte(before), &card); err != nil {
			return err
		}
	}
	card, err := next(card, m, at)
	if err != nil {
		return err
	}
	past, err := repeatsOf(ctx, tx, userID)
	if err != nil {
		return err
	}
	card = stretch(card, m, at, holdsFor(past))
	_, err = tx.ExecContext(ctx, `UPDATE review_ideas SET card = ?, due_at = ? WHERE id = ?`, toJSON(card), card.Due.Unix(), ideaID)
	return err
}

// unmarked returns errAnswered when the question, or a later one about its idea, has a mark.
func unmarked(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, q *question) error {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM review_marks WHERE idea_id = ? AND question_id >= ?`, q.ideaID, q.id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return errAnswered
	}
	return nil
}

func (s store) unmarked(ctx context.Context, q *question) error { return unmarked(ctx, s.db, q) }

// addMark marks the question, schedules its idea and adds the question to ask next, all or
// nothing. A question, or one before the last marked, can't be marked twice (errAnswered).
func (s store) addMark(ctx context.Context, userID int64, q *question, m Mark, nextKind Kind, nextText string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var before string
	var practisedAt int64
	err = tx.QueryRowContext(ctx, `SELECT card, practised_at FROM review_ideas WHERE id = ? AND user_id = ?`, q.ideaID, userID).Scan(&before, &practisedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if err := unmarked(ctx, tx, q); err != nil {
		return err
	}
	practised, err := since(before, practisedAt)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO review_marks (user_id, idea_id, question_id, mark, card_before, practised, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, q.ideaID, q.id, m, before, practised, now.Unix()); err != nil {
		return err
	}
	if err := moveCard(ctx, tx, userID, q.ideaID, before, m, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO review_questions (idea_id, kind, text, created_at) VALUES (?, ?, ?, ?)`,
		q.ideaID, nextKind, nextText, now.Unix()); err != nil {
		return err
	}
	// They're back: reminders start afresh.
	if _, err := tx.ExecContext(ctx, `UPDATE review_settings SET ignored = 0 WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// since says whether an idea asked about before was practised after its last review.
func since(card string, practisedAt int64) (bool, error) {
	if card == "" || practisedAt == 0 {
		return false, nil
	}
	var c fsrs.Card
	err := json.Unmarshal([]byte(card), &c)
	return practisedAt > c.LastReview.Unix(), err
}

// changeMark corrects the idea's latest mark: its schedule is worked out again from before it.
// It reports false when the question has no mark yet.
func (s store) changeMark(ctx context.Context, q *question, m Mark) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var userID, id, last, at int64
	var before string
	err = tx.QueryRowContext(ctx, `SELECT user_id, id, card_before, created_at, (SELECT max(id) FROM review_marks WHERE idea_id = ?)
		FROM review_marks WHERE question_id = ?`, q.ideaID, q.id).Scan(&userID, &id, &before, &at, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if id != last {
		return true, errAnswered
	}
	if _, err := tx.ExecContext(ctx, `UPDATE review_marks SET mark = ? WHERE id = ?`, m, id); err != nil {
		return true, err
	}
	if err := moveCard(ctx, tx, userID, q.ideaID, before, m, time.Unix(at, 0)); err != nil {
		return true, err
	}
	return true, tx.Commit()
}

// canRetry: the question was missed since start and hasn't been tried again.
const canRetry = `question_id = ? AND mark = 'missed' AND retried_at = 0 AND created_at >= ?`

func (s store) retriable(ctx context.Context, questionID int64, start time.Time) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM review_marks WHERE `+canRetry, questionID, start.Unix()).Scan(&n)
	return n > 0, err
}

func (s store) retried(ctx context.Context, questionID int64, start, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE review_marks SET retried_at = ? WHERE `+canRetry, now.Unix(), questionID, start.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
