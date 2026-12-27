-- Practising a whole book on demand, beside the schedule. practised_at is when an idea was last
-- practised (unix seconds, 0 = never); practised marks a review that came after practice, which
-- says little about how long the reader's memories last by themselves.
ALTER TABLE review_ideas ADD COLUMN practised_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE review_marks ADD COLUMN practised INTEGER NOT NULL DEFAULT 0;
