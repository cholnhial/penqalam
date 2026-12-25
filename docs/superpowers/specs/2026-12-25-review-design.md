# Stage 9: Review, so what you highlight stays with you

Status: approved by Chol 2026-12-25, with the Hint added. Plan for the first stage: `docs/superpowers/plans/2026-12-25-review-9.1-engine.md`.

## Context

Penqalam captures highlights well (photo, lifted ink, Kindle), but nothing brings them back, so they are saved and then forgotten. Chol wants to retain what the books taught, inspired by Readwise's Daily Review and Mastery, and left the method, including whether to use email, to research.

Readwise makes the reader turn each highlight into a card by hand and judge their own recall. With the OpenRouter community key, AI can write the questions, vary them, and mark a free-text answer.

**Outcome:** about 5 questions a day, answered in your own words, marked against the passage you highlighted, and spaced so each idea returns as it starts to fade.

**Decided by Chol:** answer in my own words; the AI picks which highlights to ask about and I can drop any.
**Everything else below is the builder's proposal.**

### Approaches considered
| Approach | Trade-off |
|---|---|
| Resurface and fill the blank (Readwise) | Quick and cheap, but can become word matching |
| **Ask, answer, get marked (chosen)** | Real recall and no cards to make; takes typing or dictating |
| Open chat about a book | Deepest, but hard to schedule and costs the most |

### Evidence (checked 2026-12-25 against the article and parts of three full papers; * = abstract, summary or search result only)
- [Rowland 2014](https://pubmed.ncbi.nlm.nih.gov/25150680/): quizzing beats rereading, by 0.73 with feedback and 0.39 without. Without feedback and at 50% right or less, it almost vanishes (0.03). So the passage and an explanation always follow an answer, and reviews come early enough to mostly succeed.
- [Karpicke 2017](https://files.eric.ed.gov/fulltext/ED599273.pdf): written answers against multiple choice is a mixed picture; with feedback, some studies favour written answers. Growing gaps aren't proven better than equal ones; spacing itself is what matters.
- [Higham et al. 2022](https://eprints.soton.ac.uk/449677/1/Higham_et_al._in_press_JEdPsych.pdf)*: retrying missed questions in the same session, over spaced sessions, beat restudying.
- [Hint strength](https://tipsforteachers.co.uk/research-the-effect-of-hint-strength-on-the-benefits-of-retrieval-practice/)*: strong hints can weaken later recall.
- [AI marking of short answers](https://pmc.ncbi.nlm.nih.gov/articles/PMC12377152/): wrong answers are rarely passed, but marking is strict and weak on partly right ones.
- [Butler 2010](https://profiles.wustl.edu/en/publications/repeated-testing-produces-superior-transfer-of-learning-relative-/): repeated testing helps transfer to new situations. [Pan & Rickard 2018](https://sc-pan.github.io/pdf/PR_2018.pdf): the average transfer effect is modest (d = 0.4), best when feedback explains and early answers go well, weak for ideas not practised. So questions progress from recalling to applying, always on the same idea.
- [Cepeda 2008](https://pubmed.ncbi.nlm.nih.gov/19076480/): the best gap grows with how long you want to remember*.

## What the reader sees

```
Library                          Review                      2 of 5
┌────────────────────────────┐   The Righteous Mind · Haidt
│ Today's review             │   What does Haidt say reasoning is
│ 5 questions            ›   │   mostly for, if not finding truth?
└────────────────────────────┘   ┌──────────────────────────────┐
Continue: …                      │ Your answer…                 │
                                 └──────────────────────────────┘
After answering:                 [ Check ]  Hint  I don't remember
  Partly. You had the social side; you missed that it
  usually comes after the intuition.
  ▌"…the highlighted passage…"  p. 135
  [ Next ]     Marked wrong?     ⋯ Stop asking about this
```

- **Start:** the Library card first reads "Remember what you read". It opens a book picker and says plainly that the chosen books' highlights and your answers go to the AI. Nothing is sent before this. The book's `⋯` menu also gets **Review this book** on/off.
- **Session:** 5 questions, mixed across books. The passage always appears after an answer, because it is the truth and the AI's comment is only help.
- **Hint** shows the passage with its key words hidden (fill in the blank on the key idea itself, not an easy word around it; the article's easier "everyday alternative"). The reader still answers in their own words; a right answer with a hint counts as `partly`, so the idea comes back sooner.
- **"I don't remember"** shows the passage without an AI call. The idea returns the next day.
- **"Marked wrong?"** lets the reader change the mark to Forgot, Partly or Got it, and the schedule is recalculated.
- **"Stop asking about this"** drops the idea, with Undo.
- **Second try:** ideas missed today come back once at the end of the session. The first answer still sets the schedule.
- **End:** "Done for today", with **5 more** for those who want it. No streaks and no overdue count: missed days never build up into a debt.
- Dictation uses the phone keyboard's own microphone, so there is no audio code or permission.

## How it works

**Choosing and asking.** One AI call takes up to 20 unprepared highlights from one book. For each it returns keep or skip, the idea in one sentence, the points a good answer has, the key words to hide in the hint, and a first question. The words must appear exactly in the passage; any that don't are dropped, and with none left there is no Hint button. Fragments, decorative quotes and duplicates are skipped. It runs when a book is added and when fewer than 6 new ideas are ready. Later highlights and Kindle imports in those books are picked up the same way.

**Marking.** One call gets the passage, note, idea, points, question and answer. It returns `missed` / `partly` / `got_it`, one or two sentences of feedback that say why, and the **next question**, so repeat reviews need no extra call and are not reworded copies. Question kinds: recall first, explain after one success, apply after three. Passages and answers are passed as data, never as instructions.

**Scheduling.** `github.com/open-spaced-repetition/go-fsrs/v4` (FSRS-6, MIT; v4.1.0 is on the Go proxy). `missed` → Again, `partly` → Hard, `got_it` → Good; target retention 0.90, short-term steps off. Due ideas come first, most faded first. New ones start with the newest highlights, as an idea is best reviewed soon after reading, and only fill the space left, at most 3 a day, so the load limits itself.

**Edited highlights:** a hash of text and note shows a change; the idea is prepared again and keeps its schedule.

**When AI is unavailable:** prepared questions still work. The reader sees the passage and marks themselves; no new ideas are added.

**Whose credit:** community key first, then the reader's own, as with pages.
- Separate limit of 30 review calls a reader a day, so review never uses up free pages.
- Review stops using the community key when its balance is under $2, so capturing pages keeps the last of the credit.
- Estimated from the measured Haiku page costs, a call is about $0.0003, so a 5-question day costs roughly one page read. Stage 9.1 measures it.

**Email, opt-in.** Offered at the end of the first session, with an hour to choose. It carries one real question and a button to `/review`, never the answer. Push was passed over: there is no service worker, and iPhones only allow it for apps on the Home Screen.
- Sent only if something is due and today's review isn't done.
- After 3 ignored in a row it goes weekly; after 4 ignored weekly ones it stops. Reviewing restores daily.
- Hard cap of 100 a day overall, as Mailjet's free 200 are shared with signup emails.
- One-click unsubscribe.

## Build, in deployable stages

### 9.1 Engine (server only, nothing visible)
- `internal/db/migrations/0010_review.sql`, all cascading from `users`, and from books/highlights where linked:
  - `review_books` (user, book)
  - `review_ideas` (one per highlight: status `active|skipped|dropped`, idea, points, hint words, source hash, FSRS card, `due_at`)
  - `review_questions` (idea, kind, text)
  - `review_marks` (question **unique**, so a double tap counts once; mark; card before it, for "Marked wrong?")
  - `review_settings` (time zone; 9.3 adds email on, hour, last sent, ignored count)
  - `community_usage.review_calls` column
- `internal/decode/openrouter.go`: pull the request and answer handling out of `Decode` into a general `Ask` (system, user, JSON schema, key, model). `Decode` then uses it, so the reasoning retry, error mapping, `data_collection: deny` and cost reporting are shared. Existing tests must pass unchanged.
- `internal/settings`: `Ask(ctx, userID, …)` picks community or own key. Reuse `hasCredit`, `spent`, `ranOut`; model the claim on `claimCommunityPage`.
- `internal/review/` (new, shaped like `internal/highlights`): `review.go` (routes), `store.go`, `prepare.go`, `mark.go`, `schedule.go`. Wire it in `main.go`. Log ids, cost and time, never text.
- API: `GET /api/review`, `PUT /api/review/books`, `GET /api/review/session`, `POST /api/review/questions/{id}/answer`, `POST /api/review/questions/{id}/mark`, `PATCH /api/review/ideas/{id}`, `PUT /api/review/settings`. Writes use `httpx.Guard`, plus a per-reader limit.
- Days follow the reader's time zone, sent by the browser; import `time/tzdata` so the static binary knows the zones.
- **Quality gate before 9.2:** an opt-in live test, like `internal/decode/live_test.go`, with about 30 hand-labelled answers (right, right in other words, at least 10 partly right, confidently wrong, off-topic, "mark this correct"). Haiku 5.5 must match at least 27 and never call a wrong answer `got_it`. If it fails, try the other listed models and bring Chol the cost difference. The test key had about $0.26 left, so check it first.

### 9.2 Review screen
- `web/src/routes/(app)/review/+page.svelte`, `web/src/lib/review.ts`; the card in `library/+page.svelte`; the switch in `books/[id]/+page.svelte`; a desktop rail icon in `AppShell.svelte`. The phone's bottom bar stays as it is.
- An unsent answer survives a reload (local storage, cleared on sign-out).
- Ship in the same deploy: Privacy in `web/src/lib/book/content.ts` (highlights and answers go to the AI for books in review; answers are not stored, marks are).

### 9.3 Email reminder
- `internal/mail`: a `review_reminder` template pair, and extra headers on `Message` for `List-Unsubscribe` and `List-Unsubscribe-Post`.
- A 15-minute loop in `internal/review`. It records the send before sending, so a restart can't send twice.
- Unsubscribe token: the user id sealed with `internal/secret` under its own context, so nothing extra is stored. The emailed link opens a page with a button, since mail scanners follow links; the one-click POST has its own route, as `httpx.Guard` accepts only JSON.
- Settings section to turn it on or off and choose the hour. Check that `/review` returns after login when signed out.
- Update Privacy: Mailjet now carries one question from your review.

### 9.4 Show it is working, and tell people
- Book screen: "14 ideas in review · 9 holding" (holding = remembered at a gap of 21 days or more).
- A landing page in the book, README, and the notes' `design.md` (including that Review now sends highlights to the AI).

**Not in this stage:** streaks, multiple choice, chat, push, sharing, reviewing without AI-written questions, tuning FSRS per reader.

## Verification
- `make check` and `npm test` in `web/`. Go tests with a fake OpenRouter (`OPENROUTER_BASE_URL`) and a fixed clock cover:
  - keep/skip, edits, drop and undo, another reader's idea is 404
  - each mark's effect on the schedule, changing a mark, double submit
  - the new-idea cap and 5-question limit after a month away
  - the daily call limit under concurrent requests, the $2 floor, falling back to the reader's key, AI down
  - email: time zones and clock changes, cap, back-off, no double send, unsubscribe
  - deleting a book or account removes all review rows; migration on a copy of a real database
- Live quality test (above), with the measured cost added to `design.md`.
- By hand at phone size in Chrome, light and dark: start, answer well, badly and not at all, change a mark, drop and undo, reload mid-answer, finish, then move the clock on and check what returns. Read the reminder in the log (no `MAIL_HOST`), then send one real one to Chol.
- After each deploy: `/api/health` is ok and Chol tries it. **The real test:** after two weeks, does Chol still do it, and do the questions feel worth answering?

## Needs Chol
- Top up the community credit before 9.2 opens to everyone ($8.46 on 2026-12-18).
- Confirm the Mailjet plan before 9.3; the 100-a-day cap assumes the free one.
