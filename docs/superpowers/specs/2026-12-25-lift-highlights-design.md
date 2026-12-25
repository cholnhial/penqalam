# Stage 8: lift highlighter marks off the page

## Context

Capture first tried to find highlighter marks with on-device OCR and colour rules. It was error-prone and dropped in Stage 3a.1, and today's AI prompt tells the model to ignore marks. AI models now read the pages, so Chol wants the feature back: a second template, like the page-reading one, that also lifts every highlight on the page, in any colour, including those that run on to the next page. Joining across pages already exists (`continues` / `carry` in Capture) and is reused.

**Decided by Chol**
- Lifted highlights are **saved straight away**, then adjusted or removed like any other.
- A **switch in Capture**, remembered, picks the new template. Off is today's template, unchanged.
- The **colour is kept and shown**.
- A highlight that reaches the page's last words **offers the next page**, and **joins itself** there.

**My calls (correct any)**
- The switch starts off, is remembered per device, and shows only when AI reads the pages.
- Highlighter only: no pen underlines, circles or margin notes.
- Colours: yellow, green, blue, pink, orange, purple. Highlights made by hand or imported from Kindle have none and stay yellow.
- Exports and Kindle import don't change.

**Added by Chol while building:** not for OCR. Reading on the phone never lifts highlights.

## Approach

The model flags the highlight **on the text runs it already returns** (`highlight: "none" | "yellow" | …`), just like italic. A highlight is therefore always an exact range of the page's words. A separate list of quoted passages would need matching back to the page, and fails on repeated or slightly different wording.

Whether a highlight continues is worked out in our code, by checking if it includes the last body word. The model isn't asked.

## Stage 8.1: the template, and proof that it works

**`internal/decode/page.go`**
- Add `HighlightPrompt` and `HighlightPromptVersion = 1`, built from the same shared text as `Prompt`. `Prompt` stays byte-for-byte the same. Rules that differ:
  - Split runs exactly where the ink starts and stops, and give each run its colour. Several highlights and several colours may be on one page.
  - Follow a highlight across lines and paragraphs, up to the page's first or last word.
  - Mark only words with ink behind them. Ignore show-through from the other side, offset specks, stains, shadows, yellowed paper, and the facing page.
  - A stroke that slightly overshoots or misses a letter covers the whole word. When unsure, use `none`.
  - A word cut by a hyphen at the foot of the page stays as printed ("sci-"), so `joinPages` can rejoin it.
- Turn `schema` into `pageSchema(highlights bool)`. The strict schema gains the required `highlight` enum only when asked.
- `modelPage.page()` carries the colour to the run. `none` becomes empty, and an unknown colour becomes yellow.

**`internal/decode/decode.go`, `openrouter.go`**: add `Run.Highlight` (`json:"highlight,omitempty"`) and `Options.Highlights`. `Decode` picks the prompt and schema. `Markdown()` shows marks as `==yellow:text==` for the live test.

**`internal/settings/settings.go`, `community.go`**: `POST /api/decode` takes an optional `highlights: true`, passed to both the free reader and the reader's own key.

**Live test** (`live_test.go`): add `PENQALAM_LIVE_HIGHLIGHTS=1`, run against every offered model.

**Gate before 8.2.** `page.jpg` must give exactly one highlight, "There's nothing transcendental about them.", ignoring its yellow specks and the facing page's marks. `page2.jpeg` must give none.

These two photos don't cover the main cases, so **Chol needs to supply**:
- an OpenRouter key in the environment for the test run;
- a page with several colours;
- two consecutive pages with a highlight running across the break.

The free reader's Claude Haiku 5.5 is the main risk, as it was only benchmarked on plain text. If it misses marks, I stop and bring Chol the accuracy and cost per model before choosing another for lifted pages.

## Stage 8.2: Capture lifts, saves and joins

**Colour storage**
- `internal/db/migrations/0009_highlight_color.sql`: `ALTER TABLE highlights ADD COLUMN color TEXT NOT NULL DEFAULT ''`.
- `internal/highlights/{highlights,store,search}.go`: accept a validated `color` on POST, and return it from list, get and search.
- `web/src/lib/highlights.ts`: `color` on `Highlight` and `addHighlight`.

**Finding the highlights: new `web/src/lib/capture/lift.ts`** (pure, unit-tested)
- `lifted(doc, flat)`: word ranges with their colour. A word takes the colour covering most of its letters. Neighbouring words of one colour are one highlight, across paragraphs too. Footnote markers don't break a range.
- `carryOn(...)` returns `join`, `ask` or `drop` (table below).
- `alreadySaved(existing, text, pageNumber)`: finds a saved copy, so retaking a page doesn't save everything twice. It also recognises a part of a highlight already joined over two pages.
- In `doc.ts`, add `highlight` to `Run` and to `same()`, so pieces keep their colour.

**`web/src/routes/(app)/capture/+page.svelte`**, in `read()`, after the page opens:
1. Get the book's saved highlights (`listHighlights`). An exact copy is adopted with its server ID; part of a joined one is skipped. If the list can't be fetched, save anyway.
2. Add the rest as passages and save them **one after another**, so the book keeps the page's order. Reuse `makePassage`, `send` and `chains`.
3. If the last one reaches `bodyEnd`, set `page.continues` and a new `offered` flag. The existing "Your highlight continues on the next page" strip then appears, with its Take a photo and dismiss buttons.
4. On the next photo, decide what to do with the carried passage:

| Next page | Result |
|---|---|
| Opens with a highlight in the same colour, or in any colour when the passage broke off mid-sentence or was made by hand | **Join** through the existing `finish()`. If it reaches the foot again, offer a third page |
| Doesn't open with one, but the passage broke off mid-sentence, or the reader used the arrow | **Ask**: today's flow with Finish |
| Doesn't open with one, and the passage ended a sentence | **Drop** the offer; the saved part stays |
| Page numbers show it isn't the following page, and the carry was only offered | **Drop** |

If the first part never reached the server, `drop` becomes `ask`, so nothing is lost.

**What the reader sees**
```
[cover] The Righteous Mind                 Change
Lift highlights from the page              ( ●)
Saves what you marked with a highlighter.
```
- After reading: "3 highlights lifted and saved", or "No highlighter marks found on this page. You can still select passages below."
- If the phone had to read the page instead, the notice adds that highlights couldn't be lifted.
- Switch: a small `ui/switch` over bits-ui (already installed), with its value in `localStorage`.
- `decoders/types.ts` and `openrouter.ts` pass the choice along.

**Colour on screen**
- `app.css`: five more `--hl-*` tokens, light and dark, as muted as the yellow.
- A small `highlightColor.ts` maps each colour to literal Tailwind classes.
- Used in `PageText.svelte`, the Capture list, the book screen and search. Colour is also named in text for screen readers.

## Docs and release

- Update the README (Capture, Highlights API), `design.md` (Stage 3a.1's decision is reversed) and `open-questions.md` item 2.
- Save this design as `docs/superpowers/specs/2026-12-25-lift-highlights-design.md`.
- One commit per stage, each with its `journal-intent` entry. Pushing to `main` deploys, so I push only on Chol's word.
- Leave the untracked `filtered_rules_export_2026-12-19.json` out of commits.
- The landing page still says "Leave the highlighter on the desk". I leave it alone; mentioning this feature there is a later choice.

## Verification

1. **Go tests:**
   - the plain request is unchanged when the switch is off;
   - the highlight prompt and schema are used when it's on, with both keys;
   - colours are parsed, validated, stored and returned;
   - the migration runs on an existing database.
2. **Vitest** for `lift.ts`:
   - several colours, touching colours, a mark over two paragraphs, part of a word, footnotes at the foot;
   - every row of the table above;
   - retaking a page, before and after a join.
3. `make check`, `cd web && npm test`, `make build`.
4. **Live test** against the real photos (the 8.1 gate).
5. **In Chrome at phone size**, with a fake OpenRouter through `OPENROUTER_BASE_URL`:
   - switch on, read a page with three colours, reload, and check they're on the book screen in order;
   - read two pages with a highlight across the break, and check for one entry, "Pages 135–136";
   - retake a page and check nothing is doubled;
   - dismiss an offer; adjust, remove and undo a lifted highlight;
   - switch off, and check Capture behaves as today; check light and dark.
6. **On Chol's phone** after deploy: a real highlighted book, including a page break.
