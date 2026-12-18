-- The community reader (Chol, Stage 6): Penqalam's shared OpenRouter key reads pages first, up to
-- 30 a reader a day (UTC). community_usage counts each reader's pages on it per day: only a
-- count, never the pages. Rows older than two days are pruned; deleting the account deletes them.
-- decoder 'openrouter' now means "read with AI" (the community key, then the reader's own key);
-- 'device' means the phone only. Readers on the phone move to the community reader, and can
-- choose the phone again in Settings.

CREATE TABLE community_usage (
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    day     TEXT    NOT NULL, -- YYYY-MM-DD, UTC
    pages   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, day)
);

UPDATE user_settings SET decoder = 'openrouter' WHERE decoder = 'device';
