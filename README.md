# Penqalam

*memories in ink* — capture the highlights and notes from the physical books you read.

A browser app (installable PWA) served by one Go binary with the Svelte frontend embedded.
It runs free at [penqalam.com](https://penqalam.com), and you can run your own (below).
Licensed under the [GNU AGPL-3.0](LICENSE).

## Stack
- **Backend:** Go, single static binary (`CGO_ENABLED=0`), SQLite through the pure-Go
  `modernc.org/sqlite` driver, argon2id passwords.
  - `internal/db`: opens the database (WAL) and applies `migrations/NNNN_*.sql` in order.
  - `internal/auth`: register, confirm email, log in/out, password reset, sessions.
  - `internal/mail`: SMTP and email templates.
  - `internal/server`: routes and the embedded single-page app.
- **Frontend:** SvelteKit 2 as a single-page app (adapter-static), with one prerendered page,
  the book at `/` (below) + Tailwind CSS v4 +
  shadcn-svelte components (copied into `web/src/lib/components/ui`, restyled through the brand
  tokens in `web/src/app.css`). Built into `web/dist` and embedded via `web/embed.go`.

## Develop
Needs Go (any version from 1.21 on; `go.mod` pins the toolchain and Go downloads it) and
Node ≥ 20.19.

```bash
make install   # npm ci in web/
make dev       # Go on :8080, Vite on :5173 (proxies /api) → http://localhost:5173
make check     # go vet, go test, svelte-check
make run       # build the binary and run it → http://localhost:8080
```

Environment:

| Variable | Default | |
|---|---|---|
| `PORT` | `8080` | |
| `DATA_DIR` | `./data` | SQLite database; the server uses `/var/lib/penqalam` |
| `SERVER_ADDRESS` | all interfaces | the server sets `127.0.0.1` |
| `MAIL_HOST` | unset | SMTP relay; when unset, emails are printed to the log instead (development) |
| `MAIL_PORT` | `587` | STARTTLS is required; `465` uses implicit TLS |
| `MAIL_USERNAME`, `MAIL_PASSWORD` | unset | SMTP credentials |
| `MAIL_FROM` | `Penqalam <no-reply@penqalam.com>` | |
| `APP_BASE_URL` | `https://penqalam.com` | links in emails, the only Origin allowed on API writes, and `Secure` cookies when https |
| `GOOGLE_BOOKS_API_KEY` | unset | enables Google Books as the second book catalog; without it only Open Library is used |
| `OPENLIBRARY_BASE_URL`, `OPENLIBRARY_COVERS_URL`, `GOOGLE_BOOKS_BASE_URL`, `GOOGLE_BOOKS_COVERS_URL` | the public APIs | for tests (CI points Open Library at a closed port) |
| `OPENROUTER_COMMUNITY_API_KEY` | unset | turns on the free reader: this OpenRouter key reads pages first (Claude Haiku 5.5, 30 pages a reader a day) while its account has credit |
| `KINDLE_IMPORT_USERS` | unset | who may import from Kindle: emails separated by commas, `*` for everyone, unset for nobody |
| `REVIEW_EMAILS_PER_DAY` | `100` | the most review reminders sent in a day (UTC); `0` turns them off. Keep room in the mail plan for sign-up and password emails |
| `OPENROUTER_BASE_URL` | `https://openrouter.ai/api/v1` | for tests (a fake OpenRouter) |

## Accounts
Email + password. A new account must confirm its email before it can log in; login with the
right password but an unconfirmed email answers `403 email_unverified`, and the page offers a new
link. Confirmation links last 24 hours, reset links 1 hour; both work once. Resetting a password
signs out every device. Sessions are an HttpOnly cookie (`penqalam_session`, 30 days, extended
when used). Login, registration and email requests are rate-limited per IP, and each address gets
at most one email per minute per kind.

API (`/api/auth/…`, JSON): `register`, `login`, `logout`, `me`, `verify`, `resend-verification`,
`forgot-password`, `reset-password`, `delete-account`. Errors are `{"error": "<code>", "message": "<for people>"}`.

**Delete account** (Settings) takes `{"email"}`, which must match the signed-in account
(`400 email_mismatch` otherwise), and deletes the user row; every table cascades from it, so
books, highlights, settings (with the sealed key), sessions and email tokens go with it. Nightly
backups age out within 14 days.

## Books
Add a book by scanning its barcode (the phone camera reads the EAN-13 on the back; the
browser's `BarcodeDetector` where it supports EAN-13, otherwise ZXing compiled to WebAssembly,
bundled with the app) or by searching by title. The Go server looks books up in **Open Library**
first and **Google Books** second (when it errors or finds nothing), caches answers in memory,
and proxies covers through `/api/covers/{ol|gb}/{id}`, cached on disk in `DATA_DIR/cache/covers`.
Browsers never contact either catalog. Requests send only the ISBN or the search text, with
`User-Agent: Penqalam/<version> (+https://penqalam.com)`; errors are logged without the URL, so
the API key and search text stay out of the log.

When every catalog is failing (down, rate-limited, out of quota) and only then, the app offers
to add the book by hand. Such a book gets a random cloth-coloured cover and a "Failed to fetch
book info" alert; tapping it (or **Refresh book info** in the book's `⋯` menu) looks it up again
(by ISBN if it has one, otherwise by title and author, accepting only a matching title).

API (`/api/…`, signed in): `GET catalog/search?q=`, `GET catalog/isbn/{isbn}`,
`GET covers/{src}/{id}?size=S|M|L`, `GET books`, `POST books` (`{info}` from a catalog result or
`{manual: {title, author, isbn}}`; `409 already_added` returns the existing book), `GET books/{id}`,
`PUT books/{id}/current`, `POST books/{id}/refresh`, `DELETE books/{id}`. `503 catalog_unavailable` means every catalog failed.

## Capture
Choose **Make current read** in a book’s options menu or select a book when you first open Capture.
The selection follows your account across devices. Browsing and practice leave it in place.
**Change** lets you capture in another book for one visit or make it your current read.
The library response returns the pinned book in `continue`, or `null` when none is selected.

`/capture` photographs a page and reads it, as taken (nothing cropped or painted out), into a digital page (`PageDoc`: blocks of styled text, like an ebook).
Decoders are pluggable (`web/src/lib/capture/decoders/`, and `internal/decode` on the server):
- **The free reader** (when `OPENROUTER_COMMUNITY_API_KEY` is set): the server's own OpenRouter key reads pages first, with Claude Haiku 5.5, up to 30 pages a reader a day (counted in `community_usage`), while the key's account keeps more than $0.10 of credit (asked at most once a minute; `internal/settings/community.go`). Readers who choose the phone in Settings never use it.
- **OpenRouter**, with the reader's own key from Settings, for pages the free reader can't take: the server sends the page to the model the reader chose from a benchmarked list, through providers that don't keep or train on prompts, with a prompt that transcribes it in the book's own format and style (`internal/decode/openrouter.go`). Keys are sealed with AES-256-GCM under `DATA_DIR/secret.key` (`internal/secret`) and only the last 4 characters are shown. `OPENROUTER_BASE_URL` points the server at a fake for tests.
- **Tesseract.js on the device**: used when there's no key, and as the fallback when OpenRouter fails. It reads a grey copy with the light evened out (`light.ts`), turned upright if the photo is sideways (`orient.ts`), and drops words outside the page's main column (`layout.ts`).

The page is shown as text and highlighted like an e-reader: long-press a word, drag the two marks, **Highlight**. The image, layout and page code is in `web/src/lib/capture/` (unit-tested with Vitest, `npm test`) and the reading view in `web/src/lib/components/PageText.svelte`.
An opt-in live test reads real photos with OpenRouter: `OPENROUTER_API_KEY=… PENQALAM_LIVE_IMAGES=page.jpg go test ./internal/decode -run Live -v`.
**Lifting highlights:** with the switch in Capture on (off at first, remembered per device), `POST /api/decode` gets `highlights: true`, and the model reads the page with `HighlightPrompt`, which also marks each run of text with the colour of the highlighter ink over it. `lift.ts` turns those into ranges of words, saved straight away in their colour. One that runs to the page's last word offers the next page and is joined when that page opens with its rest. Photographing a page again doesn't save its highlights twice. Only the AI reader lifts; Tesseract never does.
Add `PENQALAM_LIVE_HIGHLIGHTS=1` to the live test to check lifting.
The OCR engine and English model are copied from `node_modules` into `web/static/ocr/<versions>/` at build time (`web/ocr.config.js`).
They are served by Penqalam with permanent caching; nothing is fetched from a CDN, and the photo is not uploaded.

A floating search finds a phrase on the page and selects it (`findPhrase` in `doc.ts`, `PageSearch.svelte`).

## Highlights
Highlights are saved to the book as they're made, each with the page number read from the photo (editable) and which decoder read the page (`internal/highlights`).

**Importing from Kindle** (in progress; `internal/kindle`): an Android app reads the reader's Kindle notebook on their own phone and sends only the books, their covers and the notes here. Kindle's cover replaces the catalogs' one; books that aren't on Kindle keep theirs. It is linked with a one-time code and gets a token that can import and nothing else; Amazon sign-ins never reach the server. Importing again adds only what's new, keeps edits made in Penqalam and doesn't bring back what was deleted.
The server keeps only the highlight: no page photo and no page text. The open page (its text, photo and highlights) stays on the phone in IndexedDB until the reader replaces it with a new photo (`web/src/lib/capture/current.svelte.ts`), and is cleared on sign-out.

API (`/api/…`, signed in): `GET books/{id}/highlights` (sorted by page, then by time), `POST books/{id}/highlights` (`{text, pageNumber, engine, color?}` → 201; `color` is yellow, green, blue, pink, orange or purple, for a lifted highlight), `PATCH highlights/{id}` (`{text?, pageNumber?, note?}`), `DELETE highlights/{id}` (204).
Text is 1–5,000 characters, the page number up to 20 and the note up to 5,000 (`400 invalid`). Another reader's book or highlight is `404 not_found`. Writes are limited to 120 per reader, refilled at 2 a second (`429`). Deleting a book deletes its highlights; `GET books` and `GET books/{id}` report `highlightCount`.

## Review
A few questions a day about the highlights in the books a reader puts in review (`internal/review`,
`web/src/lib/review.ts`). The AI picks the ideas worth recalling and asks about them, the reader
answers in their own words, and the AI marks the answer against the passage: got it, partly or
missed. FSRS-6 decides when each idea comes back, at about a 90% chance it's still remembered.
After 100 repeat reviews the gaps also follow the reader's own memory (`tune.go`).

- **A day** is at most 5 questions, 3 of them new, in the reader's time zone. Missed ones are asked
  once more at the end.
- **Which book** (`turns.go`): of the new ones, 2 are from the book being read (the newest highlights
  in the last 14 days) and 1 from the others in turn. One place a
  day is kept for a new one, twice for the book being read and then once for another, unless more
  than 10 are due. A Kindle book's first import doesn't count as reading it; later syncs do.
- **Practice** (`practice.go`): every question of one book, whenever the reader likes. Those due today
  count as usual. The rest leave the schedule alone, except that an idea forgotten comes back
  tomorrow. Marking practice may take 15 AI calls a day (an answer takes one, a missed one two);
  after that readers mark themselves.
- **Fair questions** (`prepare.go`, `mark.go`): each highlight is sent with the two on either side,
  and one with no question that has a single fair answer is skipped. An answer marked missed gets a
  second look: if the question was too loose, it's partly. Raising `rules` has every question made again.
- **Bad question** (`reject.go`): the answer doesn't count, and the idea waits for another question.
  After three it isn't asked about any more.
- **What's sent:** nothing until the reader chooses books. Then those books' highlights, notes,
  titles and authors, and the answers they write, go through OpenRouter, on the community key while
  it has credit (30 review calls a reader a day), else on the reader's own key.
- **What's kept:** ideas, questions, marks and the schedule. Answers never are, and neither answers
  nor passages are logged.
- **Reminders** are optional; see [Email](#email).

API (`/api/review…`, signed in): `GET` (today at a glance), `GET|PUT books`,
`GET books/{id}/stopped|session`, `GET session` (`?more=1` for another round),
`POST questions/{id}/answer|mark|retry|practice|reject`, `PATCH ideas/{id}` (`{dropped}`), `GET|PUT settings`.
`POST unsubscribe?token=…` needs no sign-in.

## The book (landing page)
Signed-out visitors to `/` get the Penqalam book: the landing page drawn as a book whose pages
turn in 3D (two-page spreads on a wide screen, one page at a time on a phone; drag, scroll, arrow
keys or the contents). It is the one prerendered page (`web/src/routes/+page.ts`), so search
engines read real HTML; the rest of the app is client-rendered from `spa.html`. The Go server
sends signed-in readers from `/` to `/library` unless the link asks for a chapter
(`/?read=privacy`, `/?read=terms`), and marks the answer `Vary: Cookie`, `Cache-Control: no-cache, private`.
The copy, including Privacy and Terms, is in `web/src/lib/book/content.ts`; the turning logic
in `flip.ts` and the page layout in `pages.ts` (both unit-tested); the screenshots in `shots/`.

## Run your own Penqalam
Penqalam is one binary and one SQLite file, so it runs on any small Linux server.

1. **Build** (Go and Node as above):
   ```bash
   make build     # web/ is built and embedded → ./penqalam
   ```
   or by hand: `cd web && npm ci && npm run build && cd .. && CGO_ENABLED=0 go build -o penqalam .`
2. **Configure** with the environment variables above. At least set `APP_BASE_URL` to the
   address people will use (it's the only Origin the API accepts, and decides `Secure` cookies)
   and `DATA_DIR` to a directory the server can write. Without `MAIL_HOST`, confirmation and
   reset emails are printed to the log, which is enough for a server just for you: copy the
   link from the log.
3. **Run** it behind a reverse proxy that terminates HTTPS. `deploy/penqalam.service` is a
   hardened systemd unit and `deploy/nginx/penqalam.com.conf` an nginx block to adapt (change
   the server name and port). `penqalam backup` with `deploy/penqalam-backup.{service,timer}`
   keeps nightly snapshots.
4. **Reading pages:** each reader adds their own OpenRouter key in Settings; without one, pages
   are read on the phone. To read pages for everyone on your own credit, set
   `OPENROUTER_COMMUNITY_API_KEY` (and ideally a credit limit on that key at OpenRouter). Nothing else needs an account anywhere. `GOOGLE_BOOKS_API_KEY` is
   optional and adds a second book catalog.

The landing page, Privacy and Terms describe penqalam.com; edit `web/src/lib/book/content.ts`
for your own server.

## Backups
`penqalam backup` writes a consistent snapshot of the database (`VACUUM INTO`, safe while the
server runs) to `DATA_DIR/backups/penqalam-YYYYMMDD-HHMMSS.db` and keeps the newest 14. On the
server `penqalam-backup.timer` runs it nightly at about 03:30 (`systemctl list-timers penqalam-backup`;
run one now with `systemctl start penqalam-backup`). Backups stay on the same server for now.

Restore:

```bash
systemctl stop penqalam
cd /var/lib/penqalam
cp penqalam.db penqalam.db.before-restore           # keep what was there
cp backups/penqalam-20261218-033012.db penqalam.db  # the snapshot to restore
rm -f penqalam.db-wal penqalam.db-shm
chown penqalam:penqalam penqalam.db && chmod 600 penqalam.db
systemctl start penqalam
```

## Email
Templates live in `internal/mail/templates/` and are compiled into the binary. Each email is a
pair of files: `<name>.txt` (text/template, defines `subject` and `text`) and `<name>.html`
(html/template, defines `title` and `content`, wrapped in the shared `layout.html`, which also
provides `heading`, `button` and `fallback-link`). Add the name as a constant in
`internal/mail/mailer.go` and sample data in `mail_test.go`; the tests render every template.
All templates are parsed at startup, so a broken one stops the server from starting.

An email can also define `preview` (what the inbox shows beside the subject) and `reason` (why it
was sent, in the footer).

**Review reminders** (`internal/review/remind.go`): one question by email, for readers who ask for
it, at their hour and only on days with something to review and nothing reviewed yet. After 3
without a review they turn weekly, and after 4 weekly ones they pause until the next review.
The server looks every quarter of an hour by the clock, prepares the questions of anyone whose hour
is 15 minutes away, and sends up to 3 hours late if it was down.
`REVIEW_EMAILS_PER_DAY` is the limit across all readers. The default suits Mailjet's free plan (200
emails a day). When more readers are due one than that, those longest without an email or a
review get them, whatever their hour, and the log says so: move to a bigger plan and raise it.

Send yourself a test email with the current settings:

```bash
./penqalam mail-test you@example.com                     # locally: printed to the log
# on the server, with the deployed settings:
sudo bash -c 'set -a; . /opt/penqalam/.env; set +a; /opt/penqalam/penqalam mail-test you@example.com'
```

## Deploy
Every push to `main` runs `.github/workflows/deploy.yml`: build and test, smoke-test the binary,
then copy it over SSH to the server, install the systemd units (`deploy/penqalam.service`, and the
nightly backup `deploy/penqalam-backup.{service,timer}`), add the
nginx block (`deploy/nginx/penqalam.com.conf`) if missing, and get a Let's Encrypt certificate on
the first run. The app listens on `127.0.0.1:8092` behind nginx.

Repository setup: an environment named **Deployment** with the secrets `SSH_HOST`, `SSH_USER`
(root, or a user that can manage systemd and nginx), `SSH_PRIVATE_KEY`, and `MAIL_HOST`,
`MAIL_USERNAME`, `MAIL_PASSWORD`, `GOOGLE_BOOKS_API_KEY` (written to `/opt/penqalam/.env`, root-only). `REVIEW_EMAILS_PER_DAY`, a variable or a secret, is optional. DNS for
`penqalam.com` must point at the server before the first deploy; `www.penqalam.com` is added to
the certificate on the first deploy after its DNS record exists.

Rollback: the previous binary is kept as `/opt/penqalam/penqalam.prev`.

### The Kindle app
Changes only in `android/` don't redeploy the site. To release the app, raise `android/version`,
commit, and push a matching tag, such as `android-v1.2`: `.github/workflows/android.yml` builds
and signs the APK and attaches it to a GitHub release, where Settings links to it. It needs the
**Deployment** environment's secrets `ANDROID_KEYSTORE_BASE64` and `ANDROID_KEYSTORE_PASSWORD`. **Keep a backup of
that key:** without it, readers can't update and must reinstall. Besides Amazon, the app only
talks to penqalam.com; for your own server, change the address in `android/build.sh`.

## Licence
Penqalam is free software under the [GNU Affero General Public License v3.0](LICENSE). If you
run a modified version for others over a network, you must offer them its source.
