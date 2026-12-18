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

// orDefault copies the row, or gives the defaults when the reader has none yet.
func (r *row) orDefault() row {
	if r == nil {
		return row{decoder: Device, model: decode.DefaultModel}
	}
	c := *r
	if c.model == "" {
		c.model = decode.DefaultModel
	}
	if c.decoder == "" {
		c.decoder = Device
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
