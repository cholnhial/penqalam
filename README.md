# Penqalam

*memories in ink* — capture the highlights and notes from the physical books you read.

A browser app (installable PWA) served by one Go binary with the Svelte frontend embedded.
Design notes, brand and logo sources live outside this repo, in the `ideas/book-highlights`
notes folder.

## Stack
- **Backend:** Go, single static binary (`CGO_ENABLED=0`), SQLite through the pure-Go
  `modernc.org/sqlite` driver, argon2id passwords.
  - `internal/db`: opens the database (WAL) and applies `migrations/NNNN_*.sql` in order.
  - `internal/auth`: register, confirm email, log in/out, password reset, sessions.
  - `internal/mail`: SMTP and email templates.
  - `internal/server`: routes and the embedded single-page app.
- **Frontend:** SvelteKit 2 in SPA mode (adapter-static, no SSR) + Tailwind CSS v4 +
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

## Accounts
Email + password. A new account must confirm its email before it can log in; login with the
right password but an unconfirmed email answers `403 email_unverified`, and the page offers a new
link. Confirmation links last 24 hours, reset links 1 hour; both work once. Resetting a password
signs out every device. Sessions are an HttpOnly cookie (`penqalam_session`, 30 days, extended
when used). Login, registration and email requests are rate-limited per IP, and each address gets
at most one email per minute per kind.

API (`/api/auth/…`, JSON): `register`, `login`, `logout`, `me`, `verify`, `resend-verification`,
`forgot-password`, `reset-password`. Errors are `{"error": "<code>", "message": "<for people>"}`.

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
`POST books/{id}/refresh`, `DELETE books/{id}`. `503 catalog_unavailable` means every catalog failed.

## Capture
`/capture` photographs a page and reads it, as taken (nothing cropped or painted out), into a digital page (`PageDoc`: blocks of styled text, like an ebook).
Decoders are pluggable (`web/src/lib/capture/decoders/`, and `internal/decode` on the server):
- **OpenAI**, with the reader's own key from Settings: the server sends the page to the Responses API with a prompt that transcribes it in the book's own format and style (`internal/decode/openai.go`). Keys are sealed with AES-256-GCM under `DATA_DIR/secret.key` (`internal/secret`) and only the last 4 characters are shown. `OPENAI_BASE_URL` points the server at a fake for tests.
- **Tesseract.js on the device**: used when there's no key, and as the fallback when OpenAI fails. It reads a grey copy with the light evened out (`light.ts`), turned upright if the photo is sideways (`orient.ts`), and drops words outside the page's main column (`layout.ts`).

The page is shown as text and highlighted like an e-reader: long-press a word, drag the two marks, **Highlight**. The image, layout and page code is in `web/src/lib/capture/` (unit-tested with Vitest, `npm test`) and the reading view in `web/src/lib/components/PageText.svelte`.
An opt-in live test reads real photos with OpenAI: `OPENAI_API_KEY=… PENQALAM_LIVE_IMAGES=page.jpg go test ./internal/decode -run Live -v`.
The OCR engine and English model are copied from `node_modules` into `web/static/ocr/<versions>/` at build time (`web/ocr.config.js`).
They are served by Penqalam with permanent caching; nothing is fetched from a CDN, and the photo is not uploaded.

Capture asks which book the page is from. A floating search finds a phrase on the page and selects it (`findPhrase` in `doc.ts`, `PageSearch.svelte`).

## Highlights
Highlights are saved to the book as they're made, each with the page number read from the photo (editable) and which decoder read the page (`internal/highlights`).
The server keeps only the highlight: no page photo and no page text. The open page (its text, photo and highlights) stays on the phone in IndexedDB until the reader takes a new photo or picks another book (`web/src/lib/capture/current.svelte.ts`), and is cleared on sign-out.

API (`/api/…`, signed in): `GET books/{id}/highlights` (sorted by page, then by time), `POST books/{id}/highlights` (`{text, pageNumber, engine}` → 201), `PATCH highlights/{id}` (`{text?, pageNumber?, note?}`), `DELETE highlights/{id}` (204).
Text is 1–5,000 characters, the page number up to 20 and the note up to 5,000 (`400 invalid`). Another reader's book or highlight is `404 not_found`. Writes are limited to 120 per reader, refilled at 2 a second (`429`). Deleting a book deletes its highlights; `GET books` and `GET books/{id}` report `highlightCount`.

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
`MAIL_USERNAME`, `MAIL_PASSWORD`, `GOOGLE_BOOKS_API_KEY` (written to `/opt/penqalam/.env`, root-only). DNS for
`penqalam.com` must point at the server before the first deploy; `www.penqalam.com` is added to
the certificate on the first deploy after its DNS record exists.

Rollback: the previous binary is kept as `/opt/penqalam/penqalam.prev`.
