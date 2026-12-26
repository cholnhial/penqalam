# Books in review: easier to reach, read and change

## Context

Review (Stages 9.1 and 9.2) is live. Chol asked for a UX uplift of the "Books in review" screen, judged with usability heuristics. The review design itself doesn't change; it stays in `docs/superpowers/specs/2026-12-25-review-design.md`.

**Cause:** one form serves two jobs: agreeing to start, done once, and looking after the books, done often. The second job inherits the pitch, the consent note and the Save button of the first.

### What's wrong (all confirmed by Chol, except where marked)

| Heuristic | Problem for the reader |
|---|---|
| Visibility of status | A tick and a highlight count. Nothing says what is being learned, or whether it works. |
| Recognition, efficiency | "Choose books" only shows when there are no questions left. Mid-review there is no way to the list. |
| Control and freedom | Leaving by "Library" drops changes silently. A stopped idea can never be brought back after Next. |
| Consistency | A book's `⋯` menu applies at once; this screen needs Save. Save then sends the reader to questions instead of confirming. |
| Minimalist design | The pitch and a seven-line privacy note stay for ever, between the list and Save. |
| Flexibility | Books in and out of review are mixed, with no search for long lists. |
| Preventing worry (my finding) | Nothing says that taking a book out keeps its progress, though it does. |

**Decided by Chol:** fix all of these, with search; bring back stopped ideas; one quiet progress line per book. The rest below is my proposal.

## What the reader sees

```
← Review                                 Review (any time)
Books in review                          ← Library      2 of 5  [Books]
[ Find a book            ]

IN REVIEW · 2                            Stopped ideas, opened in place
┌──────────────────────────────────┐     ┌──────────────────────────────┐
│ ▯ The Righteous Mind        (on) │     │ "Reason is the servant…"     │
│   14 ideas · 9 holding           │     │  p. 135          [Ask again] │
│   2 stopped ›                    │     └──────────────────────────────┘
│ ▯ Deep Work                 (on) │
│   Getting ideas ready…           │
└──────────────────────────────────┘
ADD A BOOK · 12
┌──────────────────────────────────┐
│ ▯ Atomic Habits            (off) │
│   31 highlights                  │
│ ▯ Thinking, Fast and Slow  (off) │
│   8 ideas kept from before       │
└──────────────────────────────────┘
"Holding" means you'd still know it after three weeks or more.
Highlights, notes and your answers go to the AI. What's sent ›
```

- **Reach:** a **Books** button at the top right of Review in every state (question, preparing, done, nothing due). It replaces "Choose books". A half-written answer is already kept.
- **Own address:** `/review/books`, so Back works. Its back link goes to Review.
- **Changes apply at once** with a switch, like the book menu. No Save or Cancel. A toast confirms: `"Deep Work" is out of review. Its progress is kept.` with **Undo**. If it fails, the switch goes back and says why.
- **A switched book stays where it is** until the next visit, so rows don't jump under a finger. Section counts update.
- **Order:** in review by title; the rest by last opened, as in the Library.
- **Search:** shown with more than 5 books. Matches title or author, across both sections. "No books match."
- **Progress line:**
  - being prepared: "Getting ideas ready…"
  - none asked yet: "6 ideas ready"; none made yet: "Waiting its turn"
  - otherwise "14 ideas · 9 holding", without "0 holding"
  - AI unavailable: one notice above the list, not on every row
- **Stopped ideas:** "2 stopped" opens the list under the book; **Ask again** returns an idea with its schedule.
- **Privacy note:** one line, with the full text behind "What's sent".
- **First time (`/review`, not started):** still ticks and one **Start reviewing** button, because this is where the reader agrees. It gains the search and a button that stays in view above the bottom bar with the count ("Start with 2 books"). What goes to the AI stays visible beside the button; provider and credit details move behind "What's sent".

## How

**Server (`internal/review`)**, no migration:
- `GET /api/review/books` → `{preparing, failed, books: [{bookId, inReview, ready, ideas, holding, stopped}]}` for books in review or with ideas from before.
  - `ready`: active, never asked. `ideas`: active and asked. `holding`: of those, `json_extract(card, '$.ScheduledDays') >= 21`; a missed one drops out by itself, as its gap shrinks. `stopped`: dropped.
- `GET /api/review/books/{id}/stopped` → `{ideas: [{ideaId, passage, pageNumber}]}`; 404 for another reader's book.
- Bringing back uses the existing `PATCH /api/review/ideas/{id}` (`store.setDropped`), which keeps the schedule. An idea edited while stopped is prepared again by the existing `edited()` path.

**Web:**
- New `web/src/routes/(app)/review/books/+page.svelte` and `web/src/lib/components/ReviewBookRow.svelte`.
- `web/src/lib/review.ts`: the two calls, plus pure functions `bookLine(status, preparing)`, `findBooks(books, q)` and `sections(books, statuses, q)`. `toggleBook` gains a "reader has already agreed" option, because it refuses when no book is left in review and Undo of the last one must work. Toggles run one at a time, since each replaces the whole set.
- `ReviewBooks.svelte` keeps only the first-time form. The full disclosure text moves to a small shared component so both screens say the same.
- `review/+page.svelte`: the Books button. If no book is in review, `/review/books` sends the reader to `/review`, except straight after switching the last one off, so Undo stays possible.
- `books/[id]/+page.svelte`: the menu's "out of your review" toast also says progress is kept.
- Reuse: `ui/switch`, `Input`, `BookCover` (hidden from screen readers, as now), `relogin`, `highlightEdge`-style quote cards, and Capture's "Filter your books" pattern.
- While `preparing`, look again every 2 s; stop on leaving. Refresh on return to the tab.
- Accessibility: each switch is named by its book, targets are 44 px, the stopped list uses `aria-expanded`.

**Not included:** bars or charts, sorting options, bulk switches, progress on the book's own page (Stage 9.4), and anything about how questions are chosen.

## Order of work
1. Server: the two routes, tests first.
2. `review.ts` functions, tests first.
3. The books screen, stopped ideas, and the Books button.
4. The first-time form.
5. Browser checks, one independent review, fixes. Update the notes' `ui.md`.

Local commits with journal entries. Pushing deploys the site, so that waits for Chol's word.

## Verification
- **Go:** counts for ready, asked, holding (20 and 21 days) and stopped; a missed idea stops holding; books taken out keep their counts; another reader's book is 404; Ask again keeps the schedule.
- **Vitest:** every wording of the progress line; search by title and author, ignoring case; section order; toggling the last book off and undoing it.
- **Browser** (built binary, fake AI, throwaway database; phone and desktop, light and dark), with 0, 1, 6 and 40 books and long titles:
  - Books is reachable mid-question, and the half-written answer is still there on return
  - switch on, off, Undo, a failed save, two quick switches
  - stop an idea, find it, ask again, and see it asked
  - Start stays in view with 40 books, and nothing is sent before it
  - keyboard only
- `make check` and `npm test`. Then Chol tries it: can you say, in a few seconds, which books you're learning and how each is going?
