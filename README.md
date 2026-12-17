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

## Accounts
Email + password. A new account must confirm its email before it can log in; login with the
right password but an unconfirmed email answers `403 email_unverified`, and the page offers a new
link. Confirmation links last 24 hours, reset links 1 hour; both work once. Resetting a password
signs out every device. Sessions are an HttpOnly cookie (`penqalam_session`, 30 days, extended
when used). Login, registration and email requests are rate-limited per IP, and each address gets
at most one email per minute per kind.

API (`/api/auth/…`, JSON): `register`, `login`, `logout`, `me`, `verify`, `resend-verification`,
`forgot-password`, `reset-password`. Errors are `{"error": "<code>", "message": "<for people>"}`.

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
then copy it over SSH to the server, install the systemd unit (`deploy/penqalam.service`), add the
nginx block (`deploy/nginx/penqalam.com.conf`) if missing, and get a Let's Encrypt certificate on
the first run. The app listens on `127.0.0.1:8092` behind nginx.

Repository setup: an environment named **Deployment** with the secrets `SSH_HOST`, `SSH_USER`
(root, or a user that can manage systemd and nginx), `SSH_PRIVATE_KEY`, and `MAIL_HOST`,
`MAIL_USERNAME`, `MAIL_PASSWORD` (written to `/opt/penqalam/.env`, root-only). DNS for
`penqalam.com` must point at the server before the first deploy; `www.penqalam.com` is added to
the certificate on the first deploy after its DNS record exists.

Rollback: the previous binary is kept as `/opt/penqalam/penqalam.prev`.
