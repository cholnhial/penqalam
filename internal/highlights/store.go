package highlights

import (
	"context"
	"database/sql"
	"errors"
)

var errNotFound = errors.New("highlights: not found")

type store struct{ db *sql.DB }

const columns = `id, book_id, text, note, page_number, engine, location, color, created_at, updated_at`

func scan(row interface{ Scan(...any) error }) (*Highlight, error) {
	var h Highlight
	err := row.Scan(&h.ID, &h.BookID, &h.Text, &h.Note, &h.PageNumber, &h.Engine, &h.Location, &h.Color, &h.CreatedAt, &h.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	return &h, err
}

func (s store) ownsBook(ctx context.Context, userID, bookID int64) bool {
	var one int
	return s.db.QueryRowContext(ctx, `SELECT 1 FROM books WHERE id = ? AND user_id = ?`, bookID, userID).Scan(&one) == nil
}

func (s store) list(ctx context.Context, userID, bookID int64) ([]Highlight, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM highlights WHERE user_id = ? AND book_id = ?
		ORDER BY created_at, id`, userID, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Highlight{}
	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func (s store) get(ctx context.Context, userID, id int64) (*Highlight, error) {
	return scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM highlights WHERE id = ? AND user_id = ?`, id, userID))
}

func (s store) add(ctx context.Context, userID, bookID int64, h Highlight, now int64) (*Highlight, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO highlights (user_id, book_id, text, page_number, engine, color, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, userID, bookID, h.Text, h.PageNumber, h.Engine, h.Color, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.get(ctx, userID, id)
}

func (s store) update(ctx context.Context, userID int64, h *Highlight) error {
	_, err := s.db.ExecContext(ctx, `UPDATE highlights SET text = ?, note = ?, page_number = ?, updated_at = ?
		WHERE id = ? AND user_id = ?`, h.Text, h.Note, h.PageNumber, h.UpdatedAt, h.ID, userID)
	return err
}

func (s store) delete(ctx context.Context, userID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A deleted Kindle highlight is remembered, so the next import doesn't bring it back.
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO kindle_removed (user_id, asin, kindle_id)
		SELECT h.user_id, b.kindle_asin, h.kindle_id FROM highlights h JOIN books b ON b.id = h.book_id
		WHERE h.id = ? AND h.user_id = ? AND h.kindle_id IS NOT NULL AND b.kindle_asin IS NOT NULL`, id, userID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM highlights WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return tx.Commit()
}
