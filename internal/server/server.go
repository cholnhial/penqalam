// Package server wires the HTTP routes: the JSON API under /api and the embedded single-page app
// for everything else.
package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

func init() {
	// Not in Go's built-in table; browsers expect this type for the PWA manifest.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// API is a group of /api routes (e.g. *auth.Service).
type API interface {
	Routes(mux *http.ServeMux)
}

// Sessions tells whether a request comes from a signed-in reader. *auth.Service is one; New
// finds it among the APIs to decide what / serves.
type Sessions interface {
	SignedIn(w http.ResponseWriter, r *http.Request) bool
}

// Reporter adds fields to /api/health (the settings service reports the free reader's credit).
type Reporter interface {
	Health(ctx context.Context) map[string]string
}

// New returns the app's handler. static is the built web app: index.html is the prerendered
// book (the landing page) and spa.html the shell for every client-side route. version is
// reported by /api/health.
func New(static fs.FS, version string, apis ...API) http.Handler {
	mux := http.NewServeMux()
	var sessions Sessions
	var reporters []Reporter
	for _, api := range apis {
		api.Routes(mux)
		if s, ok := api.(Sessions); ok {
			sessions = s
		}
		if rp, ok := api.(Reporter); ok {
			reporters = append(reporters, rp)
		}
	}

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]string{}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		for _, rp := range reporters {
			for k, v := range rp.Health(ctx) {
				out[k] = v
			}
		}
		out["status"], out["version"] = "ok", version // the server is up, whatever is reported
		writeJSON(w, http.StatusOK, out)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	// Where the Kindle app up to 1.1 sends readers back to.
	mux.Handle("GET /books", http.RedirectHandler("/library", http.StatusFound))
	mux.Handle("/", spa(static, sessions))

	return securityHeaders(mux)
}

// spa serves files from static. / is the book for newcomers; a signed-in reader is sent to
// their library unless they asked for a page of the book (/?read=terms). Unknown paths without
// a file extension are client-side routes and get spa.html; unknown paths with one (a missing
// script, image, font) are a real 404.
func spa(static fs.FS, sessions Sessions) http.Handler {
	files := http.FileServerFS(static)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "index.html" {
			// What / shows depends on the session cookie, so caches must keep them apart.
			w.Header().Set("Vary", "Cookie")
			if r.URL.RawQuery == "" && sessions != nil && sessions.SignedIn(w, r) {
				w.Header().Set("Cache-Control", "no-cache, private")
				http.Redirect(w, r, "/library", http.StatusFound)
				return
			}
			serveHTML(w, r, static, "index.html", "no-cache, private")
			return
		}
		if name == "spa.html" {
			serveHTML(w, r, static, "spa.html", "no-cache")
			return
		}

		if info, err := fs.Stat(static, name); err == nil && !info.IsDir() {
			switch {
			case strings.HasPrefix(name, "_app/immutable/"), strings.HasPrefix(name, "ocr/"):
				// SvelteKit puts a content hash in every file name in _app/immutable; the OCR
				// engine lives in a folder named after its versions (web/ocr.config.js).
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case name == "_app/version.json":
				// Polled by the app to notice a new deploy.
				w.Header().Set("Cache-Control", "no-cache")
			default:
				w.Header().Set("Cache-Control", "public, max-age=3600")
			}
			files.ServeHTTP(w, r)
			return
		}

		if path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}
		serveHTML(w, r, static, "spa.html", "no-cache")
	})
}

// serveHTML sends a page of the app. It is always revalidated, so a deploy shows up at once:
// it names the new hashed assets.
func serveHTML(w http.ResponseWriter, r *http.Request, static fs.FS, name, cache string) {
	data, err := fs.ReadFile(static, name)
	if err != nil {
		http.Error(w, "web app not built", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", cache)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		// The camera is for scanning barcodes and photographing pages, on our own pages only.
		h.Set("Permissions-Policy", "camera=(self), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
