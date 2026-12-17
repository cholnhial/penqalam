-- A reader's settings for decoding page photos. decoder: 'device' (Tesseract, on the phone) or
-- a server decoder ('openai'). openai_key is the reader's own API key, sealed by
-- internal/secret under DATA_DIR/secret.key; openai_key_hint is its last 4 characters, the only
-- part ever shown. Times are unix seconds.

CREATE TABLE user_settings (
    user_id         INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    decoder         TEXT    NOT NULL DEFAULT 'device',
    openai_model    TEXT    NOT NULL DEFAULT '',
    openai_key      BLOB,
    openai_key_hint TEXT    NOT NULL DEFAULT '',
    updated_at      INTEGER NOT NULL
);
