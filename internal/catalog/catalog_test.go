package catalog

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNormalizeISBN(t *testing.T) {
	cases := map[string]string{
		"9780571258246":     "9780571258246",
		"978-0-571-25824-6": "9780571258246",
		"0140144323":        "9780140144321", // ISBN-10 → 13
		"0-679-73172-5":     "9780679731726",
		"080442957X":        "9780804429573", // X check digit
	}
	for in, want := range cases {
		if got, ok := NormalizeISBN(in); !ok || got != want {
			t.Errorf("%s → %s, %v; want %s", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "9780571258247", "0140144324", "1234567890123", "12345", "97805712582x6", "abc"} {
		if got, ok := NormalizeISBN(bad); ok {
			t.Errorf("%q accepted as %s", bad, got)
		}
	}
}

// fake serves one catalog: status and body per path prefix, counting calls.
type fake struct {
	srv   *httptest.Server
	calls atomic.Int32
}

func newFake(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *fake {
	f := &fake{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		handler(w, r)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func fixture(name string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile("testdata/" + name)
		w.Write(b)
	}
}

func status(code int, body string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		w.Write([]byte(body))
	}
}

func client(ol, gb *fake, key string) *Client {
	cfg := Config{UserAgent: "Penqalam/test"}
	if ol != nil {
		cfg.OpenLibraryURL = ol.srv.URL
	}
	if gb != nil {
		cfg.GoogleBooksURL = gb.srv.URL
		cfg.GoogleBooksKey = key
	}
	return New(cfg)
}

func TestOpenLibraryISBN(t *testing.T) {
	var ua string
	ol := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		if r.URL.Path != "/api/books" || r.URL.Query().Get("bibkeys") != "ISBN:9780571258246" {
			t.Errorf("request %s", r.URL)
		}
		fixture("ol_isbn.json")(w, r)
	})
	info, err := client(ol, nil, "").ByISBN(context.Background(), "978-0-571-25824-6")
	if err != nil {
		t.Fatal(err)
	}
	want := Info{Title: "The Remains of the Day", Authors: []string{"Kazuo Ishiguro"}, ISBN: "9780571258246",
		Publisher: "Faber & Faber, Limited", Published: "2005", PageCount: 258, Source: "openlibrary", SourceID: "OL28443817M", CoverKey: "ol:12397925"}
	if !equal(*info, want) {
		t.Fatalf("got %+v\nwant %+v", *info, want)
	}
	if ua != "Penqalam/test" {
		t.Errorf("User-Agent = %q", ua)
	}
}

func TestOpenLibrarySearch(t *testing.T) {
	ol := newFake(t, fixture("ol_search.json"))
	res, err := client(ol, nil, "").Search(context.Background(), "  the remains   of the day ")
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 {
		t.Fatalf("results = %+v", res)
	}
	want := Info{Title: "The Remains of the Day", EditionTitle: "Remains of the Day", Authors: []string{"Kazuo Ishiguro"}, ISBN: "9780571154913",
		Publisher: "Faber Faber Inc", Published: "July 1996", Source: "openlibrary", SourceID: "OL7856480M", CoverKey: "ol:95742"}
	if !equal(res[0], want) {
		t.Fatalf("got %+v\nwant %+v", res[0], want)
	}
	if res[1].SourceID != "OL1W" || res[1].CoverKey != "" || res[1].Published != "2000" {
		t.Fatalf("work without editions: %+v", res[1])
	}
}

func TestGoogleBooks(t *testing.T) {
	var key string
	gb := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		key = r.URL.Query().Get("key")
		fixture("gb_volumes.json")(w, r)
	})
	ol := newFake(t, fixture("empty_ol.json")) // unreadable → error → fallback
	info, err := client(ol, gb, "secret").ByISBN(context.Background(), "0679731725")
	if err != nil {
		t.Fatal(err)
	}
	if key != "secret" {
		t.Errorf("key = %q", key)
	}
	want := Info{Title: "The Remains of the Day", Authors: []string{"Kazuo Ishiguro"}, ISBN: "9780679731726",
		Publisher: "Vintage", Published: "1990", PageCount: 245, Source: "googlebooks", SourceID: "abcDEF12345", CoverKey: "gb:abcDEF12345"}
	if !equal(*info, want) {
		t.Fatalf("got %+v\nwant %+v", *info, want)
	}
}

func TestFallbackRules(t *testing.T) {
	ctx := context.Background()
	isbn := "9780571258246"
	olDown := func() *fake { return newFake(t, status(503, "")) }
	olEmpty := func() *fake { return newFake(t, status(200, "{}")) }
	gbQuota := func() *fake { return newFake(t, status(429, `{"error":{"message":"Quota exceeded"}}`)) }
	gbEmpty := func() *fake { return newFake(t, status(200, `{"totalItems":0}`)) }
	gbHas := func() *fake { return newFake(t, fixture("gb_volumes.json")) }

	cases := []struct {
		name    string
		ol, gb  *fake
		key     string
		wantErr error
		wantSrc string
	}{
		{"OL down, GB has it", olDown(), gbHas(), "k", nil, "googlebooks"},
		{"OL lacks it, GB has it", olEmpty(), gbHas(), "k", nil, "googlebooks"},
		{"both down", olDown(), gbQuota(), "k", ErrUnavailable, ""},
		{"neither has it", olEmpty(), gbEmpty(), "k", ErrNotFound, ""},
		{"OL lacks it, GB down: can't be sure", olEmpty(), gbQuota(), "k", ErrUnavailable, ""},
		{"OL down, no Google key", olDown(), gbHas(), "", ErrUnavailable, ""},
		{"OL lacks it, no Google key", olEmpty(), gbHas(), "", ErrNotFound, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := client(tc.ol, tc.gb, tc.key)
			info, err := c.ByISBN(ctx, isbn)
			if !errors.Is(err, tc.wantErr) || (err == nil) != (tc.wantErr == nil) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantSrc != "" && info.Source != tc.wantSrc {
				t.Fatalf("source = %s", info.Source)
			}
			if tc.key == "" && tc.gb.calls.Load() != 0 {
				t.Fatal("Google Books called without a key")
			}
		})
	}

	// Search: OL down → GB; OL zero results → GB; both down → unavailable; both empty → [].
	c := client(olDown(), gbHas(), "k")
	if res, err := c.Search(ctx, "remains"); err != nil || len(res) != 1 || res[0].Source != "googlebooks" {
		t.Fatalf("search fallback: %+v, %v", res, err)
	}
	c = client(newFake(t, status(200, `{"docs":[]}`)), gbHas(), "k")
	if res, err := c.Search(ctx, "remains"); err != nil || len(res) != 1 {
		t.Fatalf("search after empty OL: %+v, %v", res, err)
	}
	c = client(olDown(), gbQuota(), "k")
	if _, err := c.Search(ctx, "remains"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("search both down: %v", err)
	}
	c = client(newFake(t, status(200, `{"docs":[]}`)), gbEmpty(), "k")
	if res, err := c.Search(ctx, "zzz"); err != nil || res == nil || len(res) != 0 {
		t.Fatalf("search nothing: %#v, %v", res, err)
	}
}

func TestCaching(t *testing.T) {
	ol := newFake(t, fixture("ol_isbn.json"))
	c := client(ol, nil, "")
	for i := 0; i < 3; i++ {
		info, err := c.ByISBN(context.Background(), "9780571258246")
		if err != nil {
			t.Fatal(err)
		}
		info.Title = "mutated" // callers get copies
	}
	if n := ol.calls.Load(); n != 1 {
		t.Fatalf("upstream calls = %d, want 1", n)
	}
	info, _ := c.ByISBN(context.Background(), "9780571258246")
	if info.Title != "The Remains of the Day" {
		t.Fatal("cache entry was mutated by a caller")
	}

	// Failures are not cached: the next request tries again.
	down := newFake(t, status(503, ""))
	c = client(down, nil, "")
	c.ByISBN(context.Background(), "9780571258246")
	c.ByISBN(context.Background(), "9780571258246")
	if n := down.calls.Load(); n != 2 {
		t.Fatalf("calls after failures = %d, want 2", n)
	}
}

func TestCovers(t *testing.T) {
	jpeg := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, []byte(strings.Repeat("x", 100))...)
	up := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/b/id/123-M.jpg" && r.URL.Query().Get("default") == "false":
			w.Write(jpeg)
		case r.URL.Path == "/b/id/999-M.jpg":
			w.WriteHeader(404)
		case r.URL.Path == "/b/id/777-M.jpg":
			w.Write([]byte("<html>not an image</html>"))
		case r.URL.Path == "/b/id/888-M.jpg":
			w.Write(make([]byte, maxCoverBytes+10))
		default:
			t.Errorf("unexpected %s", r.URL)
		}
	})
	dir := t.TempDir()
	c := New(Config{OpenLibraryCover: up.srv.URL, CacheDir: dir})
	ctx := context.Background()

	data, ct, err := c.Cover(ctx, "ol", "123", "M")
	if err != nil || ct != "image/jpeg" || len(data) != len(jpeg) {
		t.Fatalf("cover = %d bytes, %s, %v", len(data), ct, err)
	}
	if _, _, err := c.Cover(ctx, "ol", "123", "M"); err != nil {
		t.Fatal(err)
	}
	if n := up.calls.Load(); n != 1 {
		t.Fatalf("upstream calls = %d; second request should come from disk", n)
	}
	if _, err := os.Stat(dir + "/ol-123-M"); err != nil {
		t.Fatal("cover not cached on disk")
	}

	if _, _, err := c.Cover(ctx, "ol", "999", "M"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing cover: %v", err)
	}
	if _, _, err := c.Cover(ctx, "ol", "777", "M"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("non-image: %v", err)
	}
	if _, _, err := c.Cover(ctx, "ol", "888", "M"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("oversized: %v", err)
	}
	for _, bad := range [][3]string{{"ol", "../etc", "M"}, {"ol", "12a", "M"}, {"ol", "123", "XL"}, {"gb", "abcDEF12345", "M"}, {"xx", "1", "M"}} {
		if _, _, err := c.Cover(ctx, bad[0], bad[1], bad[2]); !errors.Is(err, ErrBadCover) {
			t.Errorf("%v: %v", bad, err)
		}
	}
	if !ValidCoverKey("ol:95742") || !ValidCoverKey("gb:abcDEF12345") || ValidCoverKey("ol:x") || ValidCoverKey("95742") {
		t.Error("ValidCoverKey")
	}
}

func equal(a, b Info) bool { return reflect.DeepEqual(a, b) }

// A failed request must not put the API key or the search text in the server log.
func TestErrorsLeaveOutURL(t *testing.T) {
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	dead := "http://127.0.0.1:9"
	c := New(Config{OpenLibraryURL: dead, GoogleBooksURL: dead, GoogleBooksKey: "SECRETKEY123"})
	if _, err := c.Search(context.Background(), "my private reading"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if _, err := c.ByISBN(context.Background(), "9780571258246"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	out := buf.String()
	if out == "" || strings.Contains(out, "SECRETKEY123") || strings.Contains(out, "private") {
		t.Fatalf("log = %q", out)
	}
}
