-- Review (Chol, Stage 9): questions about what a reader highlighted, answered in their own words
-- and spaced further apart as they remember. Only books the reader puts in review are sent to the
-- AI. Marks are kept, answers never. Times are unix seconds.

CREATE TABLE review_books (
    user_id  INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    book_id  INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    added_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, book_id)
);

-- One idea per highlight. 'skipped': the AI found nothing worth recalling; 'dropped': the reader
-- asked not to be asked. source_hash is the text and note it was made from, to notice edits.
CREATE TABLE review_ideas (
    id           INTEGER PRIMARY KEY,
    user_id      INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    book_id      INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
    highlight_id INTEGER NOT NULL UNIQUE REFERENCES highlights (id) ON DELETE CASCADE,
    status       TEXT    NOT NULL CHECK (status IN ('active', 'skipped', 'dropped')),
    idea         TEXT    NOT NULL DEFAULT '',
    points       TEXT    NOT NULL DEFAULT '[]', -- JSON: what a good answer has
    hide         TEXT    NOT NULL DEFAULT '[]', -- JSON: words of the passage the hint hides
    source_hash  TEXT    NOT NULL,
    card         TEXT    NOT NULL DEFAULT '',   -- the FSRS card, JSON; '' = never asked
    due_at       INTEGER NOT NULL DEFAULT 0,    -- 0 = never asked
    created_at   INTEGER NOT NULL
);
CREATE INDEX review_ideas_due ON review_ideas (user_id, status, due_at);
CREATE INDEX review_ideas_book ON review_ideas (book_id);

-- An idea's newest question is the one to ask next.
CREATE TABLE review_questions (
    id         INTEGER PRIMARY KEY,
    idea_id    INTEGER NOT NULL REFERENCES review_ideas (id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK (kind IN ('recall', 'explain', 'apply')),
    text       TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX review_questions_idea ON review_questions (idea_id);

-- card_before is the idea's card before the mark, so a changed mark starts from there.
CREATE TABLE review_marks (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    idea_id     INTEGER NOT NULL REFERENCES review_ideas (id) ON DELETE CASCADE,
    question_id INTEGER NOT NULL UNIQUE REFERENCES review_questions (id) ON DELETE CASCADE,
    mark        TEXT    NOT NULL CHECK (mark IN ('missed', 'partly', 'got_it')),
    card_before TEXT    NOT NULL DEFAULT '',
    retried_at  INTEGER NOT NULL DEFAULT 0, -- when a missed one was tried again; 0 = not yet
    created_at  INTEGER NOT NULL
);
CREATE INDEX review_marks_day ON review_marks (user_id, created_at);
CREATE INDEX review_marks_idea ON review_marks (idea_id);

CREATE TABLE review_settings (
    user_id   INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    time_zone TEXT    NOT NULL DEFAULT ''
);

-- Review's AI calls on the community key, counted apart from pages.
ALTER TABLE community_usage ADD COLUMN review_calls INTEGER NOT NULL DEFAULT 0;
