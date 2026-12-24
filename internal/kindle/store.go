package kindle

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/cholnhial/penqalam/internal/books"
)

var errNotFound = errors.New("kindle: not found")

type store struct{ db *sql.DB }

type reader struct {
	id    int64
	email string
}

type status struct {
	Enabled        bool  `json:"enabled"`
	Linked         bool  `json:"linked"`
	LastSyncAt     int64 `json:"lastSyncAt"`
	LastBooks      int64 `json:"lastBooks"`
	LastHighlights int64 `json:"lastHighlights"`
}

func (s store) status(ctx context.Context, userID int64) (st status, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT token_hash IS NOT NULL, last_sync_at, last_books, last_highlights
		FROM kindle_links WHERE user_id = ?`, userID).Scan(&st.Linked, &st.LastSyncAt, &st.LastBooks, &st.LastHighlights)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return st, err
}

// --- linking ---

func (s store) addCode(ctx context.Context, userID int64, hash []byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO kindle_codes (hash, user_id, expires_at) VALUES (?, ?, ?)`, hash, userID, expires.Unix())
	return err
}

func (s store) deleteExpiredCodes(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM kindle_codes WHERE expires_at <= ?`, now.Unix())
	return err
}

// link uses up a code to give its reader's phone a token, replacing any earlier one. Asking again
// with the same token answers the same, in case the phone never got the first answer.
func (s store) link(ctx context.Context, code, token []byte, now time.Time) (u reader, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return u, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `DELETE FROM kindle_codes WHERE hash = ? AND expires_at > ? RETURNING user_id`, code, now.Unix()).Scan(&u.id)
	if errors.Is(err, sql.ErrNoRows) {
		tx.Rollback()
		return s.readerByToken(ctx, token)
	}
	if err != nil {
		return u, err
	}
	if err := tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, u.id).Scan(&u.email); err != nil {
		return u, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO kindle_links (user_id, token_hash, linked_at) VALUES (?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET token_hash = excluded.token_hash, linked_at = excluded.linked_at`, u.id, token, now.Unix()); err != nil {
		return u, err
	}
	return u, tx.Commit()
}

func (s store) unlink(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE kindle_links SET token_hash = NULL WHERE user_id = ?`, userID)
	return err
}

func (s store) readerByToken(ctx context.Context, hash []byte) (u reader, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT u.id, u.email FROM kindle_links l JOIN users u ON u.id = l.user_id
		WHERE l.token_hash = ?`, hash).Scan(&u.id, &u.email)
	if errors.Is(err, sql.ErrNoRows) {
		err = errNotFound
	}
	return u, err
}

func (s store) synced(ctx context.Context, userID, nBooks, nHighlights int64, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE kindle_links SET last_sync_at = ?, last_books = ?, last_highlights = ? WHERE user_id = ?`,
		now.Unix(), nBooks, nHighlights, userID)
	return err
}

// --- what to read ---

type bookRead struct {
	annotated      string
	seenAt, readAt time.Time
}

// readBooks returns the books read in full so far, and the ones the reader deleted here.
func (s store) readBooks(ctx context.Context, userID int64) (map[string]bookRead, map[string]bool, error) {
	read, removed := map[string]bookRead{}, map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT asin, annotated, seen_at, read_at, 0 FROM kindle_books WHERE user_id = ?1
		UNION ALL SELECT asin, '', 0, 0, 1 FROM kindle_removed WHERE user_id = ?1 AND kindle_id = ''`, userID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var asin string
		var b bookRead
		var seen, at int64
		var gone bool
		if err := rows.Scan(&asin, &b.annotated, &seen, &at, &gone); err != nil {
			return nil, nil, err
		}
		if gone {
			removed[asin] = true
			continue
		}
		b.seenAt, b.readAt = time.Unix(seen, 0), time.Unix(at, 0)
		read[asin] = b
	}
	return read, removed, rows.Err()
}

// bringBack lets books the reader deleted here be imported again, as if never read. Highlights
// deleted on their own stay deleted.
func (s store) bringBack(ctx context.Context, userID int64, list []planBook) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, b := range list {
		res, err := tx.ExecContext(ctx, `DELETE FROM kindle_removed WHERE user_id = ? AND asin = ? AND kindle_id = ''`, userID, b.ASIN)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM kindle_books WHERE user_id = ? AND asin = ?`, userID, b.ASIN); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// forgetReads is bringBack for every book of a reader, and also has the others read again.
func (s store) forgetReads(ctx context.Context, userID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM kindle_removed WHERE user_id = ? AND kindle_id = ''`, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM kindle_books WHERE user_id = ?`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// --- importing ---

// version identifies a highlight's text and note, to tell an edit made here from an import.
func version(text, note string) string { return hex.EncodeToString(hash(text + "\x00" + note)) }

func (s store) importBook(ctx context.Context, userID int64, in inBook, now time.Time) (res result, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	removed := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT kindle_id FROM kindle_removed WHERE user_id = ? AND asin = ?`, userID, in.ASIN)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return res, err
		}
		removed[id] = true
	}
	if err := rows.Err(); err != nil {
		return res, err
	}
	if removed[""] { // the whole book was deleted here
		res.Removed = len(in.Highlights)
		return res, nil
	}

	bookID, isNew, err := findOrAddBook(ctx, tx, userID, in, now)
	if err != nil {
		return res, err
	}
	res.NewBook = isNew

	for _, h := range in.Highlights {
		if removed[h.ID] {
			res.Removed++
			continue
		}
		v := version(h.Text, h.Note)
		var id int64
		var text, note, last string
		err := tx.QueryRowContext(ctx, `SELECT id, text, note, kindle_hash FROM highlights WHERE book_id = ? AND kindle_id = ?`, bookID, h.ID).
			Scan(&id, &text, &note, &last)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := tx.ExecContext(ctx, `INSERT INTO highlights
				(user_id, book_id, text, note, page_number, engine, location, kindle_id, kindle_hash, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, 'kindle', ?, ?, ?, ?, ?)`,
				userID, bookID, h.Text, h.Note, h.Page, h.Location, h.ID, v, now.Unix(), now.Unix()); err != nil {
				return res, err
			}
			res.Added++
		case err != nil:
			return res, err
		case v == last || version(text, note) != last: // the same as before, or edited here
			res.Kept++
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE highlights SET text = ?, note = ?, kindle_hash = ?, updated_at = ? WHERE id = ?`,
				h.Text, h.Note, v, now.Unix(), id); err != nil {
				return res, err
			}
			res.Updated++
		}
	}
	if in.Last {
		if _, err := tx.ExecContext(ctx, `INSERT INTO kindle_books (user_id, asin, annotated, seen_at, read_at) VALUES (?1, ?2, ?3, ?4, ?4)
			ON CONFLICT (user_id, asin) DO UPDATE SET read_at = excluded.read_at, annotated = excluded.annotated,
			seen_at = CASE WHEN annotated = excluded.annotated THEN seen_at ELSE excluded.seen_at END`,
			userID, in.ASIN, in.Annotated, now.Unix()); err != nil {
			return res, err
		}
	}
	return res, tx.Commit()
}

// findOrAddBook finds the Kindle book, or joins it to a book the reader already has, or adds it.
// The same title joins, unless the authors differ. A title that only lacks the other's subtitle
// joins when the author is known to match and no second book could be meant.
func findOrAddBook(ctx context.Context, tx *sql.Tx, userID int64, in inBook, now time.Time) (id int64, isNew bool, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM books WHERE user_id = ? AND kindle_asin = ?`, userID, in.ASIN).Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, false, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, title, authors FROM books WHERE user_id = ? AND kindle_asin IS NULL ORDER BY id`, userID)
	if err != nil {
		return 0, false, err
	}
	var partly []int64
	for rows.Next() {
		var bid int64
		var title, list string
		if err := rows.Scan(&bid, &title, &list); err != nil {
			rows.Close()
			return 0, false, err
		}
		var authors []string
		_ = json.Unmarshal([]byte(list), &authors)
		switch {
		case !books.SameTitle(title, in.Title) || !books.SameAuthor(authors, in.Author):
		case books.ExactTitle(title, in.Title):
			if id == 0 {
				id = bid
			}
		case len(authors) > 0 && in.Author != "":
			partly = append(partly, bid)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, false, err
	}
	if id == 0 && len(partly) == 1 {
		id = partly[0]
	}
	if id != 0 {
		_, err := tx.ExecContext(ctx, `UPDATE books SET kindle_asin = ?, updated_at = ? WHERE id = ?`, in.ASIN, now.Unix(), id)
		return id, false, err
	}
	authors := []string{}
	if in.Author != "" {
		authors = append(authors, in.Author)
	}
	list, _ := json.Marshal(authors)
	res, err := tx.ExecContext(ctx, `INSERT INTO books (user_id, title, authors, source, cover_color, info_status, kindle_asin, created_at, updated_at)
		VALUES (?, ?, ?, 'manual', ?, 'missing', ?, ?, ?)`,
		userID, in.Title, string(list), books.CoverColors[rand.IntN(len(books.CoverColors))], in.ASIN, now.Unix(), now.Unix())
	if err != nil {
		return 0, false, err
	}
	id, err = res.LastInsertId()
	return id, true, err
}

// covered are the reader's books that have their cover from Kindle.
func (s store) covered(ctx context.Context, userID int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kindle_asin FROM books WHERE user_id = ? AND kindle_asin IS NOT NULL AND cover_key LIKE 'kd:%'`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var asin string
		if err := rows.Scan(&asin); err != nil {
			return nil, err
		}
		out[asin] = true
	}
	return out, rows.Err()
}

// setCover saves a book's cover from Kindle. The key changes with the image, so browsers never
// show an old one.
func (s store) setCover(ctx context.Context, userID int64, asin string, image []byte, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	key := hex.EncodeToString(hash(string(image)))
	var id int64
	err = tx.QueryRowContext(ctx, `UPDATE books SET cover_key = ?, updated_at = ? WHERE user_id = ? AND kindle_asin = ? RETURNING id`,
		"kd:"+key, now.Unix(), userID, asin).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO kindle_covers (book_id, hash, image) VALUES (?, ?, ?)
		ON CONFLICT (book_id) DO UPDATE SET hash = excluded.hash, image = excluded.image`, id, key, image); err != nil {
		return err
	}
	return tx.Commit()
}

// nextToFill is an imported book whose details are still missing and that wasn't tried yet.
func (s store) nextToFill(ctx context.Context, tried map[int64]bool, since time.Time) (userID, bookID int64, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT user_id, id FROM books
		WHERE kindle_asin IS NOT NULL AND info_status = 'missing' AND created_at > ? ORDER BY id`, since.Unix())
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		if err := rows.Scan(&userID, &bookID); err != nil {
			return 0, 0, err
		}
		if !tried[bookID] {
			return userID, bookID, nil
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	return 0, 0, errNotFound
}
