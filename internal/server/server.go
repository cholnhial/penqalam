// Package server wires the HTTP routes: the JSON API under /api and the embedded single-page app
// for everything else.
package server

import (
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

func init() {
	// Not in Go's built-in table; browsers expect this type for the PWA manifest.
	_ = mime.AddExtensionType(".webmanifest", "application/manifest+json")
}

// API is a group of /api routes (e.g. *auth.Service).
type API interface {
	Routes(mux *http.ServeMux)
}

// New returns the app's handler. static is the built web app (index.html at its root);
// version is reported by /api/health.
func New(static fs.FS, version string, apis ...API) http.Handler {
	mux := http.NewServeMux()
	for _, api := range apis {
		api.Routes(mux)
	}

	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": version})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	})
	mux.Handle("/", spa(static))

	return securityHeaders(mux)
}

// spa serves files from static. Unknown paths without a file extension are client-side routes
// and get index.html; unknown paths with one (a missing script, image, font) are a real 404.
func spa(static fs.FS) http.Handler {
	files := http.FileServerFS(static)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "index.html" {
			serveIndex(w, r, static)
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
		serveIndex(w, r, static)
	})
}

// serveIndex sends the app shell. It is always revalidated, so a deploy shows up at once:
// it names the new hashed assets.
func serveIndex(w http.ResponseWriter, r *http.Request, static fs.FS) {
	data, err := fs.ReadFile(static, "index.html")
	if err != nil {
		http.Error(w, "web app not built", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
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
