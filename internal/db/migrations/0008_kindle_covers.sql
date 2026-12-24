-- Covers of Kindle books, as the Kindle app sends them. Kept here and not in the cover cache: the
-- server can't download them again. books.cover_key is 'kd:' and the hash (SHA-256, hex).
CREATE TABLE kindle_covers (
    book_id INTEGER PRIMARY KEY REFERENCES books (id) ON DELETE CASCADE,
    hash    TEXT    NOT NULL,
    image   BLOB    NOT NULL -- JPEG
);
CREATE INDEX kindle_covers_hash ON kindle_covers (hash);
