-- Highlights a reader saves from a captured page. Only the passage and the page it came from are
-- kept: no page photo or page text (Chol, Stage 3b). page_number is as printed ("135", "xii"),
-- '' when unknown. engine is what read the page ('openai', 'tesseract'). Times are unix seconds.

CREATE TABLE highlights (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    book_id     INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    text        TEXT    NOT NULL,
    note        TEXT    NOT NULL DEFAULT '',
    page_number TEXT    NOT NULL DEFAULT '',
    engine      TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

CREATE INDEX highlights_book ON highlights (book_id, created_at);
CREATE INDEX highlights_user ON highlights (user_id);
