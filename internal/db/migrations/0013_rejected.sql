-- Questions the reader called bad. The idea waits until it has another; the AI is shown these, so
-- it doesn't write them again.
ALTER TABLE review_questions ADD COLUMN rejected INTEGER NOT NULL DEFAULT 0;
