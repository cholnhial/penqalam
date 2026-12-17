-- A user's books. Info comes from a catalog (Open Library, Google Books) or, when every
-- catalog was failing, from the user ('manual', info_status 'missing' until a refresh works).
-- Times are unix seconds.

CREATE TABLE books (
    id             INTEGER PRIMARY KEY,
    user_id        INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title          TEXT    NOT NULL,
    subtitle       TEXT    NOT NULL DEFAULT '',
    authors        TEXT    NOT NULL DEFAULT '[]', -- JSON array of names
    isbn           TEXT,                          -- ISBN-13, or NULL
    publisher      TEXT    NOT NULL DEFAULT '',
    published      TEXT    NOT NULL DEFAULT '',
    page_count     INTEGER NOT NULL DEFAULT 0,
    source         TEXT    NOT NULL CHECK (source IN ('openlibrary', 'googlebooks', 'manual')),
    source_id      TEXT    NOT NULL DEFAULT '',
    cover_key      TEXT    NOT NULL DEFAULT '',   -- 'ol:<id>' or 'gb:<id>'; '' = no image
    cover_color    TEXT    NOT NULL,              -- shown when there is no cover image
    info_status    TEXT    NOT NULL DEFAULT 'ok' CHECK (info_status IN ('ok', 'missing')),
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    last_opened_at INTEGER
);

CREATE UNIQUE INDEX books_user_isbn ON books (user_id, isbn) WHERE isbn IS NOT NULL;
CREATE INDEX books_user_source ON books (user_id, source, source_id);
CREATE INDEX books_user_opened ON books (user_id, last_opened_at);
