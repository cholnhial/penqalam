package books

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/cholnhial/penqalam/internal/catalog"
)

// Book is one book in a user's library, as the API returns it.
type Book struct {
	ID             int64    `json:"id"`
	Title          string   `json:"title"`
	Subtitle       string   `json:"subtitle"`
	Authors        []string `json:"authors"`
	ISBN           string   `json:"isbn"`
	Publisher      string   `json:"publisher"`
	Published      string   `json:"published"`
	PageCount      int      `json:"pageCount"`
	Source         string   `json:"source"`
	SourceID       string   `json:"sourceId"`
	CoverKey       string   `json:"coverKey"`
	CoverColor     string   `json:"coverColor"`
	InfoMissing    bool     `json:"infoMissing"`
	HighlightCount int      `json:"highlightCount"`
	CreatedAt      int64    `json:"createdAt"`
	LastOpenedAt   int64    `json:"lastOpenedAt"`
	Current        bool     `json:"current"`
}

var errNotFound = errors.New("books: not found")

type store struct{ db *sql.DB }

const bookColumns = `id, title, subtitle, authors, COALESCE(isbn, ''), publisher, published, page_count,
	source, source_id, cover_key, cover_color, info_status = 'missing' AND cover_key NOT LIKE 'kd:%', created_at, COALESCE(last_opened_at, 0),
	(SELECT COUNT(*) FROM highlights h WHERE h.book_id = books.id),
	EXISTS (SELECT 1 FROM users u WHERE u.id = books.user_id AND u.current_book_id = books.id)`

func scanBook(row interface{ Scan(...any) error }) (*Book, error) {
	var b Book
	var authors string
	if err := row.Scan(&b.ID, &b.Title, &b.Subtitle, &authors, &b.ISBN, &b.Publisher, &b.Published, &b.PageCount,
		&b.Source, &b.SourceID, &b.CoverKey, &b.CoverColor, &b.InfoMissing, &b.CreatedAt, &b.LastOpenedAt, &b.HighlightCount, &b.Current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errNotFound
		}
		return nil, err
	}
	if err := json.Unmarshal([]byte(authors), &b.Authors); err != nil || b.Authors == nil {
		b.Authors = []string{}
	}
	return &b, nil
}

func (s store) list(ctx context.Context, userID int64) ([]Book, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+bookColumns+` FROM books WHERE user_id = ?
		ORDER BY last_opened_at IS NULL, last_opened_at DESC, created_at DESC, id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Book{}
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func (s store) get(ctx context.Context, userID, id int64) (*Book, error) {
	return scanBook(s.db.QueryRowContext(ctx, `SELECT `+bookColumns+` FROM books WHERE id = ? AND user_id = ?`, id, userID))
}

// existing finds a book the user already has: same ISBN, or same catalog record.
func (s store) existing(ctx context.Context, userID int64, isbn, source, sourceID string) (*Book, error) {
	return scanBook(s.db.QueryRowContext(ctx, `SELECT `+bookColumns+` FROM books
		WHERE user_id = ?1 AND ((?2 != '' AND isbn = ?2) OR (?3 != 'manual' AND ?4 != '' AND source = ?3 AND source_id = ?4))
		ORDER BY id LIMIT 1`, userID, isbn, source, sourceID))
}

type newBook struct {
	info        catalog.Info
	color       string
	infoMissing bool
}

func (s store) insert(ctx context.Context, userID int64, nb newBook, now time.Time) (int64, error) {
	authors, _ := json.Marshal(nonNil(nb.info.Authors))
	status := "ok"
	if nb.infoMissing {
		status = "missing"
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO books
		(user_id, title, subtitle, authors, isbn, publisher, published, page_count, source, source_id, cover_key,
		 cover_color, info_status, created_at, updated_at)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		userID, nb.info.Title, nb.info.Subtitle, string(authors), nb.info.ISBN, nb.info.Publisher, nb.info.Published,
		nb.info.PageCount, nb.info.Source, nb.info.SourceID, nb.info.CoverKey, nb.color, status, now.Unix(), now.Unix())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// fillInfo replaces a book's catalog info after a successful refresh. The ISBN is only set if
// no other book of the user has it. A cover from Kindle stays.
func (s store) fillInfo(ctx context.Context, userID, id int64, info catalog.Info, now time.Time) error {
	authors, _ := json.Marshal(nonNil(info.Authors))
	// Numbered parameters: ?11 ISBN, ?12 book id, ?13 user id.
	_, err := s.db.ExecContext(ctx, `UPDATE books SET
		title = ?1, subtitle = ?2, authors = ?3, publisher = ?4, published = ?5, page_count = ?6,
		source = ?7, source_id = ?8,
		cover_key = CASE WHEN cover_key LIKE 'kd:%' THEN cover_key ELSE ?9 END, info_status = 'ok', updated_at = ?10,
		isbn = CASE
			WHEN ?11 = '' THEN isbn
			WHEN EXISTS (SELECT 1 FROM books o WHERE o.user_id = ?13 AND o.isbn = ?11 AND o.id != ?12) THEN isbn
			ELSE ?11 END
		WHERE id = ?12 AND user_id = ?13`,
		info.Title, info.Subtitle, string(authors), info.Publisher, info.Published, info.PageCount,
		info.Source, info.SourceID, info.CoverKey, now.Unix(), info.ISBN, id, userID)
	return err
}

// kindleCover is a cover the Kindle app sent, by its hash.
func (s store) kindleCover(ctx context.Context, hash string) (image []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT image FROM kindle_covers WHERE hash = ? LIMIT 1`, hash).Scan(&image)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNotFound
	}
	return image, err
}

func (s store) makeCurrent(ctx context.Context, userID, id int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE users SET current_book_id = ?1
		WHERE id = ?2 AND EXISTS (SELECT 1 FROM books WHERE id = ?1 AND user_id = ?2)`, id, userID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}

func (s store) markOpened(ctx context.Context, userID, id int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE books SET last_opened_at = ? WHERE id = ? AND user_id = ?`, now.Unix(), id, userID)
	return err
}

func (s store) delete(ctx context.Context, userID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// A deleted Kindle book is remembered, so the next import doesn't bring it back.
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO kindle_removed (user_id, asin)
		SELECT user_id, kindle_asin FROM books WHERE id = ? AND user_id = ? AND kindle_asin IS NOT NULL`, id, userID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM books WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound
	}
	return tx.Commit()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
