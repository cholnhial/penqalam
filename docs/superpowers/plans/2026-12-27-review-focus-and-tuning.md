# Review: focus on the book being read, fair turns, tuning, and better reminders

## Context

Chol chose which weaknesses in `notes/ideas/penqalam/review.md` to fix: books taking turns, mixing new questions, tuning to each reader, reminders on the hour, preparing before a reminder, and fair turns past 100 a day. (Not chosen: the Gmail tip.) Chol also asked whether the book being read now should get more focus, and for that to be tested against the research.

**The live numbers (read-only counts, 27 Dec):** 10 books in review, about 2,000 highlights, 7 marks. At 3 new ideas a day that is about two years of highlights, so *which* ideas get asked matters more than anything else here.

## Should the current book get more focus? Yes, but not everything

| Question | What the research says | Strength |
|---|---|---|
| Does being tested on what you've read so far help you learn what comes next? | Yes: [Chan et al. 2018](https://works.bepress.com/jason_chan/30), g = 0.44. This is the best reason to focus on the current book, as only there is more still to come. | Medium. [A reanalysis](https://discovery-pp.ucl.ac.uk/id/eprint/10144434) says publication bias inflates parts of it. |
| Should first questions come soon after reading? | Soon enough to still succeed ([Rowland 2014](https://pubmed.ncbi.nlm.nih.gov/25150680/), in the design doc), but [not immediately](https://www.gwern.net/doc/psychology/spaced-repetition/2007-karpicke.pdf). The next day or so suits both. | Medium. Mostly word pairs, not books. |
| Is mixing books better for memory? | Not shown for this. [Brunmair & Richter 2019](https://pubmed.ncbi.nlm.nih.gov/31556629/) find mixing helps overall (g = 0.42), mainly for telling similar things apart, and advise caution with explanatory texts. | Good |
| Could one book take over? | Spacing is the surest effect of all, so ideas already being learned must still come back on time, whatever their book. | Strong |

**Best route:** due ideas keep priority, **2 of the 3 new ideas a day come from the current book**, and the third goes round the other books. Mixing is there for variety and so no book is forgotten, not because it's proven to improve memory. The 2-to-1 split is my judgement; no study gives a number. (I read abstracts and search summaries for the new sources, not the full papers.)

## Part A: which ideas get asked (`internal/review/session.go`, `prepare.go`, `store.go`)

1. **The current book** is the book in review with the newest *reading* highlight from the last 14 days.
   - A captured highlight counts. A Kindle one counts only if it came at least a day after that book's first import, because an import dates a whole library to the same minute.
   - Nothing to set up. If the current book isn't in review it gets no focus, as nothing goes to the AI unasked.
2. **A day, still 5 questions:**
   - Due ideas first, most faded first, as now.
   - Then up to 3 new ones: 2 from the current book, 1 from the others. If either has none ready, the other fills in.
   - The current book gets **at least 1 of the 5** when it has a new idea ready, even when 5 or more are due. The idea that waits is the least faded one.
3. **The other books take turns:** the book that has gone longest without a new idea goes next, and one never asked about goes first. With no current book, all 3 come from different books this way. With 10 books, each is heard from about every 9 days, as long as due ideas leave room.
4. **Preparing follows the same order.** It replaces "fewer than 6 waiting" with: the current book has at least 4 unasked ideas, and so does each of the next 3 books in turn have at least 1. Batches are 20 highlights for the current book and 10 for others. Edited highlights and newly added books still go first, and the 3-a-run and 10-a-day limits stay.
5. **Books in review** shows "Reading now" in the current book's line, so the extra questions make sense (`shelf.go`, `bookLine` in `web/src/lib/review.ts`).

## Part B: reminders (`internal/review/remind.go`)

1. **On the hour:** check at :00, :15, :30 and :45 by the clock, and once at start.
2. **Prepare before sending:** for a reader whose hour is at most 15 minutes away, call the existing `prepareIfNeeded`. If nothing is ready at their hour, prepare and look again at the next check, within the 3-hour window. Not for paused readers or on days they aren't due an email, so no credit goes on people who won't be emailed.
3. **Fair turns past the limit:** when more readers are due that day than emails are left, only those waiting longest get one, whatever their hour. Readers who've already reviewed that day don't hold a place. Below the limit nothing changes. A few of the day's emails may go unused; that's the price of keeping it simple.

## Part C: tuning to each reader (`schedule.go`, new `tune.go`)

FSRS's full tuning fits 21 numbers and needs hundreds of reviews (Anki long asked for 400 to 1,000), and the Go library's version is still in development. With 7 marks it would only learn noise. So a smaller, safe version that waits for evidence:

- **One number per reader: how fast they forget** compared with the standard. It stretches or shortens every gap.
- Worked out from their own marks (`review_marks.card_before` already holds what's needed): did they remember as often as FSRS predicted? Missed counts as forgotten; Partly and Got it as remembered.
- **Off until 100 repeat reviews**, then it moves gradually from 1 and stays between 0.6 and 1.6.
- Worked out fresh from the marks, so there's no migration and nothing new is stored. Existing due dates don't move; each idea picks it up at its next mark.
- Chol will notice nothing from this for a month or two.

## Order
A, then B, then C, tests first, each a local commit with a journal entry. One independent review of the whole, then fixes. `notes/ideas/penqalam/review.md` updated to match (algorithm, evidence table, weaknesses closed). **Pushing waits for Chol's word.**

## Verification
- **Part A, Go tests with the fixed clock:**
  - a bulk Kindle import doesn't make a current book; a later sync does; it lapses after 14 days
  - 2 + 1 split; each side filling in for the other; 5 or more due still leaves 1 for the current book; never more than 5 a day or 3 new
  - ten books: each gets a new idea within 9 days; a book where the AI keeps nothing doesn't block the turn
  - AI calls stay within the limits; a simulated 60 days on data shaped like the live one (10 books, 2,000 highlights) shows the share per book, and that due ideas aren't piling up
- **Part B:** checks land on the quarter hours; preparing starts before the hour and only for readers due an email; with a limit of 2 and readers at different hours, everyone gets a turn over successive days.
- **Part C:** simulated readers who forget faster, the same and slower than standard end up on the right side of 1; under 100 repeat reviews the gaps are exactly as today; correcting a mark still works.
- `go vet`, all Go tests, `-race` on review, `npm run check`, vitest; Books in review checked in Chrome on phone and desktop with a fake AI.
- **After the push:** health and version, then the server log shows a reminder leaving on the hour.
