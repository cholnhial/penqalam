package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var testFS = fstest.MapFS{
	"index.html":                        {Data: []byte("<!doctype html><title>Penqalam</title>")},
	"favicon.svg":                       {Data: []byte("<svg></svg>")},
	"_app/immutable/entry/start.abc.js": {Data: []byte("console.log(1)")},
	"ocr/7.0.0/worker.min.js":           {Data: []byte("worker")},
	"_app/version.json":                 {Data: []byte(`{"version":"1"}`)},
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestHealth(t *testing.T) {
	rec := get(t, New(testFS, "abc1234"), "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" || body["version"] != "abc1234" {
		t.Fatalf("body = %v", body)
	}
}

func TestUnknownAPIIsJSON404(t *testing.T) {
	rec := get(t, New(testFS, "dev"), "/api/nope")
	if rec.Code != http.StatusNotFound || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status = %d, content-type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestStatic(t *testing.T) {
	h := New(testFS, "dev")
	tests := []struct {
		path, wantBody, wantCache string
		wantCode                  int
	}{
		{"/", "<title>Penqalam", "no-cache", 200},
		{"/index.html", "<title>Penqalam", "no-cache", 200},
		{"/library", "<title>Penqalam", "no-cache", 200},             // client-side route
		{"/books/42/highlights", "<title>Penqalam", "no-cache", 200}, // nested client-side route
		{"/favicon.svg", "<svg>", "public, max-age=3600", 200},
		{"/_app/immutable/entry/start.abc.js", "console.log", "public, max-age=31536000, immutable", 200},
		{"/ocr/7.0.0/worker.min.js", "worker", "public, max-age=31536000, immutable", 200},
		{"/_app/version.json", "version", "no-cache", 200},
		{"/_app/immutable/missing.js", "", "", 404},
		{"/missing.png", "", "", 404},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			rec := get(t, h, tc.path)
			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
			if tc.wantBody != "" && !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("body = %q, want it to contain %q", rec.Body.String(), tc.wantBody)
			}
			if tc.wantCache != "" && rec.Header().Get("Cache-Control") != tc.wantCache {
				t.Fatalf("Cache-Control = %q, want %q", rec.Header().Get("Cache-Control"), tc.wantCache)
			}
		})
	}
}

func TestNotBuilt(t *testing.T) {
	rec := get(t, New(fstest.MapFS{}, "dev"), "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestPostToPageIsRejected(t *testing.T) {
	rec := httptest.NewRecorder()
	New(testFS, "dev").ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestManifestType(t *testing.T) {
	fsys := fstest.MapFS{"site.webmanifest": {Data: []byte("{}")}}
	rec := get(t, New(fsys, "dev"), "/site.webmanifest")
	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("Content-Type = %q", ct)
	}
}

type pingAPI struct{}

func (pingAPI) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("pong")) })
}

func TestAPIsAreMounted(t *testing.T) {
	rec := get(t, New(testFS, "dev", pingAPI{}), "/api/ping")
	if rec.Code != http.StatusOK || rec.Body.String() != "pong" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}
