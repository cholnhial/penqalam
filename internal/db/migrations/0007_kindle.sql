-- Importing from Kindle (Chol, Stage 7): a small Android app reads the reader's Kindle notebook on
-- their phone and sends the books and notes here. Amazon sign-ins never reach this server.
-- Times are unix seconds; "hash" columns are SHA-256, so a leaked database holds no usable codes.

ALTER TABLE books ADD COLUMN kindle_asin TEXT; -- Amazon's book ID, or NULL
CREATE UNIQUE INDEX books_user_kindle ON books (user_id, kindle_asin) WHERE kindle_asin IS NOT NULL;

-- location is Kindle's place in a book (0 = none); many Kindle books have no page numbers.
-- kindle_hash is the text and note as last imported: when the row differs, the reader edited it.
ALTER TABLE highlights ADD COLUMN location INTEGER NOT NULL DEFAULT 0;
ALTER TABLE highlights ADD COLUMN kindle_id TEXT; -- Amazon's highlight ID, or NULL
ALTER TABLE highlights ADD COLUMN kindle_hash TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX highlights_kindle ON highlights (book_id, kindle_id) WHERE kindle_id IS NOT NULL;

-- What the reader deleted here, so the next import doesn't bring it back. kindle_id '' = the book.
CREATE TABLE kindle_removed (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    asin      TEXT    NOT NULL,
    kindle_id TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (user_id, asin, kindle_id)
);

-- When each book was last read in full, so later imports read only what changed. annotated is the
-- day Amazon says it was last highlighted, as Amazon words it; seen_at is when we first saw that.
CREATE TABLE kindle_books (
    user_id   INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    asin      TEXT    NOT NULL,
    annotated TEXT    NOT NULL,
    seen_at   INTEGER NOT NULL,
    read_at   INTEGER NOT NULL,
    PRIMARY KEY (user_id, asin)
);

-- One-time codes that link the app to an account, and the link itself (one phone per reader).
CREATE TABLE kindle_codes (
    hash       BLOB    PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
CREATE TABLE kindle_links (
    user_id         INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    token_hash      BLOB    UNIQUE, -- NULL once unlinked; the last import is still shown
    linked_at       INTEGER NOT NULL,
    last_sync_at    INTEGER NOT NULL DEFAULT 0,
    last_books      INTEGER NOT NULL DEFAULT 0,
    last_highlights INTEGER NOT NULL DEFAULT 0
);
