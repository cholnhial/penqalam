package settings

import (
	"context"
	"database/sql"
	"errors"

	"github.com/cholnhial/penqalam/internal/decode"
)

type store struct{ db *sql.DB }

// row is one reader's settings as stored; apiKey (their OpenRouter key) is sealed.
type row struct {
	decoder   string
	model     string
	apiKey    []byte
	keyHint   string
	updatedAt int64
}

// orDefault copies the row, or gives the defaults when the reader has none yet: read with AI
// (the community key, then their own; the phone when there's neither).
func (r *row) orDefault() row {
	if r == nil {
		return row{decoder: "openrouter", model: decode.DefaultModel}
	}
	c := *r
	if c.model == "" {
		c.model = decode.DefaultModel
	}
	if c.decoder == "" {
		c.decoder = "openrouter"
	}
	return c
}

// get returns the reader's settings, or nil when they have never saved any.
func (s store) get(ctx context.Context, userID int64) (*row, error) {
	var r row
	err := s.db.QueryRowContext(ctx,
		`SELECT decoder, model, api_key, api_key_hint, updated_at FROM user_settings WHERE user_id = ?`,
		userID).Scan(&r.decoder, &r.model, &r.apiKey, &r.keyHint, &r.updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s store) put(ctx context.Context, userID int64, r row) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO user_settings (user_id, decoder, model, api_key, api_key_hint, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET decoder = excluded.decoder, model = excluded.model,
			api_key = excluded.api_key, api_key_hint = excluded.api_key_hint, updated_at = excluded.updated_at`,
		userID, r.decoder, r.model, r.apiKey, r.keyHint, r.updatedAt)
	return err
}

// communityPages is how many pages the reader has read with the community key on day.
func (s store) communityPages(ctx context.Context, userID int64, day string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT pages FROM community_usage WHERE user_id = ? AND day = ?`, userID, day).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// claimCommunityPage counts one more community page for the reader on day, unless they have
// read limit already; it reports whether the page was counted. One statement, so two pages sent
// at once can't both take the last one.
func (s store) claimCommunityPage(ctx context.Context, userID int64, day string, limit int) (bool, error) {
	if limit <= 0 {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO community_usage (user_id, day, pages) VALUES (?, ?, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET pages = pages + 1 WHERE pages < ?`,
		userID, day, limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// claimReviewCall is claimCommunityPage for the AI calls of Review, which are counted apart.
func (s store) claimReviewCall(ctx context.Context, userID int64, day string, limit int) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO community_usage (user_id, day, review_calls) VALUES (?, ?, 1)
		ON CONFLICT (user_id, day) DO UPDATE SET review_calls = review_calls + 1 WHERE review_calls < ?`,
		userID, day, limit)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// pruneCommunity forgets the counts of days before day.
func (s store) pruneCommunity(ctx context.Context, before string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM community_usage WHERE day < ?`, before)
	return err
}
