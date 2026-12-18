package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// User is an account as the rest of the app sees it.
type User struct {
	ID            int64
	Email         string
	PasswordHash  string
	EmailVerified bool
}

// Token purposes, matching the email_tokens CHECK constraint.
const (
	purposeVerify = "verify"
	purposeReset  = "reset"
)

var (
	errNotFound     = errors.New("auth: not found")
	errEmailTaken   = errors.New("auth: email taken")
	errInvalidToken = errors.New("auth: invalid or expired token")
)

type store struct{ db *sql.DB }

func (s store) createUser(ctx context.Context, email, hash string, now time.Time) (*User, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) ON CONFLICT (email) DO NOTHING`,
		email, hash, now.Unix())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, errEmailTaken
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &User{ID: id, Email: email, PasswordHash: hash}, nil
}

func (s store) userByEmail(ctx context.Context, email string) (*User, error) {
	return s.scanUser(s.db.QueryRowContext(ctx,
		`SELECT id, email, password_hash, email_verified_at IS NOT NULL FROM users WHERE email = ?`, email))
}

func (s store) scanUser(row *sql.Row) (*User, error) {
	var u User
	if err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.EmailVerified); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errNotFound
		}
		return nil, err
	}
	return &u, nil
}

// --- sessions ---

func (s store) createSession(ctx context.Context, userID int64, hash []byte, userAgent string, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, created_at, expires_at, user_agent) VALUES (?, ?, ?, ?, ?)`,
		hash, userID, now.Unix(), expires.Unix(), userAgent)
	return err
}

// sessionUser returns the user for a live session and when the session expires.
func (s store) sessionUser(ctx context.Context, hash []byte, now time.Time) (*User, time.Time, error) {
	var u User
	var expires int64
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.email, u.password_hash, u.email_verified_at IS NOT NULL, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`, hash, now.Unix()).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.EmailVerified, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, time.Time{}, errNotFound
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	return &u, time.Unix(expires, 0), nil
}

func (s store) extendSession(ctx context.Context, hash []byte, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET expires_at = ? WHERE token_hash = ?`, expires.Unix(), hash)
	return err
}

// deleteUser removes the user; their sessions, tokens, books, highlights and settings go with
// them (ON DELETE CASCADE, with foreign keys on).
func (s store) deleteUser(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	return err
}

func (s store) deleteSession(ctx context.Context, hash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash)
	return err
}

// --- email tokens ---

// createEmailToken stores a new token, replacing any earlier one for the same purpose, so only
// the most recent link works.
func (s store) createEmailToken(ctx context.Context, userID int64, purpose string, hash []byte, now, expires time.Time) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM email_tokens WHERE user_id = ? AND purpose = ?`, userID, purpose); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO email_tokens (token_hash, user_id, purpose, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		hash, userID, purpose, expires.Unix(), now.Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// consumeEmailToken deletes the token and, if it was live, runs apply for its user inside the
// same transaction. A token works once, even under concurrent requests.
func (s store) consumeEmailToken(ctx context.Context, purpose string, hash []byte, now time.Time,
	apply func(tx *sql.Tx, userID int64) error) (*User, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var userID, expires int64
	err = tx.QueryRowContext(ctx,
		`DELETE FROM email_tokens WHERE token_hash = ? AND purpose = ? RETURNING user_id, expires_at`,
		hash, purpose).Scan(&userID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvalidToken
	}
	if err != nil {
		return nil, err
	}
	if expires <= now.Unix() {
		// Keep the deletion: an expired token is useless anyway.
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, errInvalidToken
	}
	if err := apply(tx, userID); err != nil {
		return nil, err
	}
	var u User
	if err := tx.QueryRowContext(ctx,
		`SELECT id, email, password_hash, email_verified_at IS NOT NULL FROM users WHERE id = ?`, userID).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.EmailVerified); err != nil {
		return nil, err
	}
	return &u, tx.Commit()
}

func markVerified(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) error {
	_, err := tx.ExecContext(ctx,
		`UPDATE users SET email_verified_at = COALESCE(email_verified_at, ?) WHERE id = ?`, now.Unix(), userID)
	return err
}

// deleteExpired removes dead sessions and tokens.
func (s store) deleteExpired(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM sessions WHERE expires_at <= ?1;
		DELETE FROM email_tokens WHERE expires_at <= ?1;`, now.Unix())
	return err
}
