# Fairer questions, and a way to reject bad ones

## Context

Chol practised The Righteous Mind and two questions made no sense. The faults are in how questions are written, not in practice, and they affect the daily review too.

I read the 16 questions made for that book (read-only, as Chol allowed). By my count about **5 of 16 are faulty**, in three ways:

| Fault | Example (from the screenshots, or described) | How many |
|---|---|---|
| **Several fair answers, one accepted.** The question is the sentence with a hole in it. | "What kind of environmental changes…?" wants "minor and inexpensive". "Accountable" is fair, but got Forgot. | 2 |
| **The highlight doesn't hold the answer.** | It says there's *more* than two things; the question asks *what else*. | 2 |
| **A fragment that points outside itself.** | "only a few of **these** concerns…" became "How many…?", wanting "a few". | 1 |

**The main cause:** the AI sees each highlight alone, often a single sentence, and isn't told what's around it. Page text isn't kept, but the neighbouring highlights are. For the first example, the highlight just before it on the same page says classes don't change behaviour. Together they give a real question: *if ethics classes don't change how people behave, what does Haidt suggest instead?*

**Chol's choices:** remake all existing questions; a "Bad question" button that replaces the question.

## Part A: better questions (`internal/review/prepare.go`, `mark.go`)

1. **Context.** Each highlight goes with the two before and two after it in the book (by Kindle location, else in the order saved), up to 600 characters each. They're used to understand it and set the scene, never as the answer. Only highlights from the same book in review, so nothing new is shared.
2. **Stricter rules in `ideasPrompt`:**
   - Skip a highlight that points to something it doesn't say ("these", "this", "he"), unless its neighbours make it clear.
   - Skip it when it only says that something varies, or that there's more, without saying what.
   - Ask about the claim, its reason or its consequence. Never ask for an adjective, a vague amount or the missing words of the sentence.
   - The question gives enough of the situation that someone who knows the book would reach this answer and no other.
3. **A check before keeping.** For each question the AI also writes the best *different* answer a well-read person might give, and whether that would be fair. If it is, the question is rewritten or the highlight skipped. If this doesn't pass the test below, a separate checking call is added, which doubles the small cost of preparing.
4. **Marking (`markPrompt`):**
   - It gets the same context.
   - A fair answer that the highlight just doesn't mention is never Forgot. It's Partly, and the feedback says what the author stressed.
   - The next question it writes follows the same rules as in 2, from one shared text.

## Part B: remake the existing questions

- `sourceHash` gets a version, so every idea made under the old rules counts as needing to be made again. This uses the existing path for edited highlights, with no migration.
- 63 waiting and 6 already asked are rewritten. The 20 skipped are looked at again, now with context. The one Chol stopped stays stopped.
- Schedules and past marks are kept. An idea with no fair question is dropped, even if it has been asked (today such ideas are always kept, so this needs its own case).
- It runs within today's limits of 3 AI calls a visit and 10 a day, so about one or two days. Ideas due soonest go first. Expected cost: a few cents.

## Part C: the "Bad question" button

- Beside **Marked wrong?**, in daily review and practice. One tap, then: "Thanks. That answer doesn't count, and you'll get a different question another day."
- **What it does:** removes the mark, puts the schedule back to before it, and rejects the question. The idea isn't asked again until it has a new one, and not that day.
- The AI is shown the rejected questions so it doesn't repeat them. After 3 rejections, or if no fair question is possible, the idea is dropped.
- **Build:**
  - `internal/db/migrations/0013_rejected.sql`: `review_questions.rejected INTEGER NOT NULL DEFAULT 0`
  - `POST /api/review/questions/{id}/reject` in new `reject.go`, reusing `review_marks.card_before` to undo, as `changeMark` does
  - `store.open` and `store.ofBook` leave out an idea whose newest question is rejected; preparing picks those ideas up first
  - `ReviewQuestion.svelte` and `web/src/lib/review.ts`

## Order
A, B, C, tests first, each a local commit with a journal entry. I review it myself, and an independent review follows when the Claude API limit allows. README and `review.md` updated. **Pushing waits for Chol's word.**

## Verification
- **Question quality, with the real model** (`live_test.go`, a few cents):
  - 24 made-up highlights with neighbours: 8 good, 8 that need their neighbours, 8 that should be skipped, covering all three faults. None copied from Chol's books.
  - Gate: at least 7 of 8 skipped correctly, 14 of the other 16 kept, and at most 1 question with a second fair answer. I read every question myself as well.
  - Run old and new prompts side by side, three times each, as the model's answers vary.
- **Marking:** the existing gate still holds (27 of 30, no wrong answer passed as right), plus 6 fair-but-unmentioned answers that must never be Forgot.
- **Go tests:** the neighbours sent are right (Kindle and photo books, first and last highlight); remaking keeps schedules, drops what can't be asked, skips stopped ideas and stays within the limits; rejecting undoes a first and a later mark exactly, in daily review and practice; a rejected question never comes back, including in the reminder email; other readers' questions.
- `go vet`, all Go tests, `-race` in four parallel parts, `npm run check`, vitest; the button in Chrome (phone and desktop) on a local copy.
- **After the push:** health and version, the remaking in the server log, then the same 16-question count on The Righteous Mind, read-only, with before and after reported to Chol.
