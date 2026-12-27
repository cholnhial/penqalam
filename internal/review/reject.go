package review

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// maxRejected bad questions about one idea, and it isn't asked about any more.
const maxRejected = 3

// handleReject takes the reader's word that a question is a bad one: their answer doesn't count,
// and the idea waits for another question.
func (s *Service) handleReject(w http.ResponseWriter, r *http.Request) {
	ctx, u := r.Context(), auth.UserFrom(r.Context())
	q, err := s.store.question(ctx, u.ID, pathID(r))
	if err == nil {
		err = s.store.inReview(ctx, u.ID, q)
	}
	if err != nil {
		fail(w, "reject", err)
		return
	}
	_, tomorrow, err := s.day(ctx, u.ID, s.now())
	var stopped bool
	if err == nil {
		stopped, err = s.store.reject(ctx, q, s.now(), tomorrow)
	}
	if err != nil {
		fail(w, "reject", err)
		return
	}
	s.prepareIfNeeded(ctx, u.ID)
	httpx.JSON(w, http.StatusOK, map[string]any{"stopped": stopped})
}

// reject puts the idea back as it was before the question's mark, if it has one, and not to be
// asked before tomorrow. Without another question its hash is cleared, which has preparing write
// one. stopped: it had too many bad ones, and isn't asked about any more.
func (s store) reject(ctx context.Context, q *question, now, tomorrow time.Time) (stopped bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var later int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM review_marks WHERE idea_id = ? AND question_id > ?`, q.ideaID, q.id).Scan(&later); err != nil {
		return false, err
	}
	if later > 0 {
		return false, errAnswered
	}
	var raw string
	var due, at int64
	if err := tx.QueryRowContext(ctx, `SELECT card, due_at FROM review_ideas WHERE id = ?`, q.ideaID).Scan(&raw, &due); err != nil {
		return false, err
	}
	err = tx.QueryRowContext(ctx, `DELETE FROM review_marks WHERE question_id = ? RETURNING card_before, created_at`, q.id).Scan(&raw, &at)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return false, err
	default:
		due = 0 // it was due when it was marked
		// The question written with the mark goes too, as it follows from a bad one. One made again
		// since the reader's page was loaded stays.
		if _, err := tx.ExecContext(ctx, `DELETE FROM review_questions WHERE id =
				(SELECT max(id) FROM review_questions WHERE idea_id = ? AND id > ? AND created_at = ?)`, q.ideaID, q.id, at); err != nil {
			return false, err
		}
	}
	if raw != "" {
		due = max(due, tomorrow.Unix())
	}
	if _, err := tx.ExecContext(ctx, `UPDATE review_questions SET rejected = 1 WHERE id = ?`, q.id); err != nil {
		return false, err
	}
	// A new idea counts as practised, which keeps it from being asked again today.
	if err := tx.QueryRowContext(ctx, `UPDATE review_ideas SET card = ?1, due_at = ?2,
			practised_at = CASE WHEN ?1 = '' THEN ?3 ELSE practised_at END,
			source_hash = CASE WHEN EXISTS (SELECT 1 FROM review_questions WHERE idea_id = ?4 AND id > ?5) THEN source_hash ELSE '' END,
			status = CASE WHEN (SELECT count(*) FROM review_questions WHERE idea_id = ?4 AND rejected = 1) >= ?6 THEN 'skipped' ELSE status END
		WHERE id = ?4 RETURNING status = 'skipped'`, raw, due, now.Unix(), q.ideaID, q.id, maxRejected).Scan(&stopped); err != nil {
		return false, err
	}
	return stopped, tx.Commit()
}
