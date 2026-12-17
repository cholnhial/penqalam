package settings

import (
	"context"
	"database/sql"
	"errors"

	"github.com/cholnhial/penqalam/internal/decode"
)

type store struct{ db *sql.DB }

// row is one reader's settings as stored; openaiKey is sealed.
type row struct {
	decoder       string
	openaiModel   string
	openaiKey     []byte
	openaiKeyHint string
	updatedAt     int64
}

// orDefault copies the row, or gives the defaults when the reader has none yet.
func (r *row) orDefault() row {
	if r == nil {
		return row{decoder: Device, openaiModel: decode.DefaultModel}
	}
	c := *r
	if c.openaiModel == "" {
		c.openaiModel = decode.DefaultModel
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
		`SELECT decoder, openai_model, openai_key, openai_key_hint, updated_at FROM user_settings WHERE user_id = ?`,
		userID).Scan(&r.decoder, &r.openaiModel, &r.openaiKey, &r.openaiKeyHint, &r.updatedAt)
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
		INSERT INTO user_settings (user_id, decoder, openai_model, openai_key, openai_key_hint, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET decoder = excluded.decoder, openai_model = excluded.openai_model,
			openai_key = excluded.openai_key, openai_key_hint = excluded.openai_key_hint, updated_at = excluded.updated_at`,
		userID, r.decoder, r.openaiModel, r.openaiKey, r.openaiKeyHint, r.updatedAt)
	return err
}
