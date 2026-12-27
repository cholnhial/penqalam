# Practise a whole book on demand

## Context

Chol wants to open a book in the Library and go through all its questions straight away, without upsetting the review algorithm.

**Would it, if we just let every answer count? Yes, in four ways:**

| If every answer counted | What goes wrong |
|---|---|
| 14 new ideas started in one sitting | They all come back about 3 days later and fill the daily review for days. Other books wait. |
| Early right answers | Each date is reset from today, so ideas are asked when they haven't had time to fade. |
| 15 to 40 answers in a day | They count as "today's 5", so daily questions from other books are skipped. |
| Answers given just after practice | They look like a good memory, so the tuning would stretch your gaps too far. |

**So it's practice, beside the schedule rather than in it.** Chol's choices: the **AI marks, with a limit**, and an idea **forgotten in practice is asked again tomorrow**.

## The rules

1. **What's asked:** every question already made for the book, except ideas you've stopped. The book has to be in review, as answers go to the AI.
2. **Order:** questions that count today, then ideas asked before (longest since practised, then most faded), then new ones.
3. **Due today counts as normal.** So do any of today's new questions that are from this book. Same marking, same schedule, and they count towards the day's 5.
4. **Everything else is practice:**
   - Got it or Partly: the schedule doesn't change.
   - Forgot, for an idea asked before: FSRS records a miss, so its gap starts small again, and it's asked tomorrow, ahead of other due ideas.
   - A new idea stays new, whatever the answer. The daily review introduces it at its own pace, but not on the day it was practised.
5. **AI marking:** 15 practice answers a day. After that you mark yourself beside the passage, as already happens when the free allowance runs out. This leaves at least half of the 30 daily calls for daily review and preparing.
6. **Tuning ignores** the next mark of an idea that was practised since its last review.
7. **Reminders:** practice shows you're active, so it restarts them if they had slowed down. It doesn't replace that day's reminder, as the daily questions are still waiting.

## What you'll see

- **Book page:** a **Practise 14 questions** button under the review line, when the book is in review and has questions.
- **Its ⋯ menu:** "Review this book" becomes "Keep in review", so it isn't confused with the button.
- **Practice:** the same question screen, with "3 of 14" and one quiet line on practice questions: "Practice. Your schedule only changes if you forget it."
- **After Forgot:** "You'll be asked again tomorrow", or for a new idea, nothing.
- **End:** "That's every question from *Title*", with Back to the book. You can leave at any point; next time starts with what you haven't practised lately.

Missed practice questions aren't repeated at the end, as they come back tomorrow.

## Build

**Migration `internal/db/migrations/0012_practice.sql`:** `review_ideas.practised_at` and `review_marks.practised`, both `INTEGER NOT NULL DEFAULT 0`.

**New `internal/review/practice.go`**
- `GET /api/review/books/{id}/session`: the items, each with `counts`. Reuses `today`, `store.questions`, `fade` and `toItems`. `404` when the book isn't the reader's or isn't in review.
- `POST /api/review/questions/{id}/practice`:
  - `{answer, hinted}` marks with the existing `judge` and sets `practised_at`. The daily count of 15 is kept per reader like `pace`; past it, the existing `review_limit` answer makes the screen switch to self-marking.
  - `{mark}` is the final mark, sent on **Next**, so "Marked wrong?" can be corrected first. Only this can change the schedule: on Forgot it stores `next(card, Missed, now)` with `due_at` at the start of tomorrow in the reader's zone. It does nothing if the idea was already reviewed or missed today, so sending it twice is harmless.
- No row goes in `review_marks`, so the day's count, turns and question difficulty stay as they are.

**Changes to existing code**
- `store.go`: `open` leaves out new ideas practised today; `addMark` sets `practised` when `practised_at` is later than the card's last review.
- `session.go`: a due idea whose `due_at` is earlier than its card's own date (missed in practice) is asked first.
- `tune.go`: `repeatsOf` skips marks with `practised = 1`.
- `web/src/lib/review.ts`: `getBookSession`, `practiseQuestion`, `Item.counts`.
- `ReviewQuestion.svelte`: a practice mode beside `again`.
- `routes/(app)/review/+page.svelte`: opened as `/review?book=12`, it runs that book and has its own end screen.
- `routes/(app)/books/[id]/+page.svelte`: the button and the menu wording.
- README, `notes/ideas/penqalam/review.md` and `ui.md`.

**Not included:** making more questions for a book on demand. Opening the book page already prepares more as its turn comes. It could be added later, but costs AI credit.

## Order
Tests first; server, then screens, each a local commit with a journal entry. One independent review, then fixes. **Pushing waits for Chol's word.**

## Verification
- **The algorithm is untouched (the main test):** two identical simulated readers over 60 days, one also practising a whole book each week and getting everything right. Their daily questions, due dates and tuning must match, apart from new ideas moved off a practice day.
- **Go tests:**
  - due questions count; practice leaves cards, today's 5 and new ideas alone
  - Forgot brings an idea back tomorrow, first, with a small gap; sent twice changes nothing more; corrected before Next changes nothing
  - a new idea practised today isn't today's new question, but can be tomorrow's
  - the 16th practice answer switches to self-marking, and daily answers are still marked
  - another reader's book, one not in review, and stopped ideas
  - heavy case: forgetting 20 in one sitting still leaves at most 5 questions a day, and the backlog clears
- `go vet`, all Go tests, `-race` on review in parallel parts, `npm run check`, vitest.
- **In the browser:** a local copy with a fake AI, in Chrome at phone and desktop sizes and on the Android emulator: button, practice, limit reached, Forgot, end, leaving and returning.
- **After the push:** health, version, and a clean migration in the server log.
