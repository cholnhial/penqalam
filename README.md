# Penqalam

*memories in ink* — capture the highlights and notes from the physical books you read.

A browser app (installable PWA) served by one Go binary with the Svelte frontend embedded.
Design notes, brand and logo sources live outside this repo, in the `ideas/book-highlights`
notes folder.

## Stack
- **Backend:** Go (stdlib so far), single static binary, `CGO_ENABLED=0`.
- **Frontend:** Svelte 5 + Vite + Tailwind CSS v4 in `web/`, built into `web/dist` and embedded
  via `web/embed.go`.

## Develop
Needs Go ≥ 1.22 and Node ≥ 20.19.

```bash
make install   # npm ci in web/
make dev       # Go on :8080, Vite on :5173 (proxies /api) → http://localhost:5173
make check     # go vet, go test, svelte-check
make run       # build the binary and run it → http://localhost:8080
```

Environment: `PORT` (default 8080), `SERVER_ADDRESS` (default all interfaces).

## Deploy
Every push to `main` runs `.github/workflows/deploy.yml`: build and test, smoke-test the binary,
then copy it over SSH to the server, install the systemd unit (`deploy/penqalam.service`), add the
nginx block (`deploy/nginx/penqalam.com.conf`) if missing, and get a Let's Encrypt certificate on
the first run. The app listens on `127.0.0.1:8092` behind nginx.

Repository setup: an environment named **Deployment** with the secrets `SSH_HOST`, `SSH_USER`
(root, or a user that can manage systemd and nginx) and `SSH_PRIVATE_KEY`. DNS for
`penqalam.com` and `www.penqalam.com` must point at the server before the first deploy.

Rollback: the previous binary is kept as `/opt/penqalam/penqalam.prev`.
