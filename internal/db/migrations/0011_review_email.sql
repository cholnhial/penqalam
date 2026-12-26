-- Review's reminder (Chol, Stage 9.3): an email with one question, at the reader's hour, only
-- for those who ask for it. emailed_at is when the last one went (unix seconds); ignored counts
-- those since the last review, so reminders back off; offer_hidden: the reader has answered the offer.
ALTER TABLE review_settings ADD COLUMN email_on     INTEGER NOT NULL DEFAULT 0;
ALTER TABLE review_settings ADD COLUMN email_hour   INTEGER NOT NULL DEFAULT 8;
ALTER TABLE review_settings ADD COLUMN emailed_at   INTEGER NOT NULL DEFAULT 0;
ALTER TABLE review_settings ADD COLUMN ignored      INTEGER NOT NULL DEFAULT 0;
ALTER TABLE review_settings ADD COLUMN offer_hidden INTEGER NOT NULL DEFAULT 0;

-- Reminders sent each UTC day, for the daily limit.
CREATE TABLE review_emails (
    day  TEXT    PRIMARY KEY, -- 2026-12-26
    sent INTEGER NOT NULL
);
