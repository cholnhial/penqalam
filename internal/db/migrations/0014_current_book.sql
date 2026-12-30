-- Opening a book is browsing history. Only the reader chooses where to capture.
ALTER TABLE users ADD COLUMN current_book_id INTEGER REFERENCES books(id) ON DELETE SET NULL;
CREATE INDEX users_current_book ON users(current_book_id) WHERE current_book_id IS NOT NULL;
