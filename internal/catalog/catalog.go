// Package catalog looks books up in public catalogs (Open Library first, Google Books as the
// fallback) and proxies their cover images, so browsers never talk to those services directly.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Info is what the catalogs know about one edition of a book.
type Info struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	// EditionTitle is the found edition's own title, which a translated work's may differ from.
	EditionTitle string   `json:"-"`
	Authors      []string `json:"authors"`
	ISBN         string   `json:"isbn,omitempty"`
	Publisher    string   `json:"publisher,omitempty"`
	Published    string   `json:"published,omitempty"`
	PageCount    int      `json:"pageCount,omitempty"`
	Source       string   `json:"source"`             // "openlibrary" | "googlebooks"
	SourceID     string   `json:"sourceId"`           // e.g. "OL7856480M" or a Google volume id
	CoverKey     string   `json:"coverKey,omitempty"` // "ol:<id>" or "gb:<volume id>"
}

var (
	// ErrNotFound: every catalog answered, and none has the book.
	ErrNotFound = errors.New("catalog: not found")
	// ErrUnavailable: no catalog found the book and at least one failed (down, rate-limited,
	// out of quota), so we can't say the book doesn't exist. Only then may users type a book in.
	ErrUnavailable = errors.New("catalog: unavailable")
)

// source is one catalog. ByISBN returns ErrNotFound when it has no such book; Search returns
// an empty slice. Any other error means the catalog failed.
type source interface {
	name() string
	byISBN(ctx context.Context, isbn string) (*Info, error)
	search(ctx context.Context, q string) ([]Info, error)
	cover(ctx context.Context, id, size string) (*http.Request, error)
}

// Config configures the catalogs. Empty URLs mean the real services.
type Config struct {
	OpenLibraryURL   string // https://openlibrary.org
	OpenLibraryCover string // https://covers.openlibrary.org
	GoogleBooksURL   string // https://www.googleapis.com
	GoogleBooksCover string // https://books.google.com
	GoogleBooksKey   string // empty: Google Books is not used
	UserAgent        string
	CacheDir         string // where cover images are kept
}

// Client looks books up across the catalogs, caching answers in memory.
type Client struct {
	sources []source
	bySrc   map[string]source
	http    *http.Client
	ua      string
	cache   *ttlCache
	covers  string
}

func New(cfg Config) *Client {
	or := func(v, d string) string {
		if v == "" {
			return d
		}
		return strings.TrimRight(v, "/")
	}
	c := &Client{
		http:   &http.Client{Timeout: 8 * time.Second},
		ua:     cfg.UserAgent,
		cache:  newTTLCache(1000),
		covers: cfg.CacheDir,
		bySrc:  map[string]source{},
	}
	ol := &openLibrary{c: c, base: or(cfg.OpenLibraryURL, "https://openlibrary.org"), coverBase: or(cfg.OpenLibraryCover, "https://covers.openlibrary.org")}
	c.sources = append(c.sources, ol)
	c.bySrc["ol"] = ol
	if cfg.GoogleBooksKey != "" {
		gb := &googleBooks{c: c, key: cfg.GoogleBooksKey, base: or(cfg.GoogleBooksURL, "https://www.googleapis.com"), coverBase: or(cfg.GoogleBooksCover, "https://books.google.com")}
		c.sources = append(c.sources, gb)
		c.bySrc["gb"] = gb
	}
	return c
}

// Sources names the catalogs in use, for the startup log.
func (c *Client) Sources() string {
	var names []string
	for _, s := range c.sources {
		names = append(names, s.name())
	}
	return strings.Join(names, ", ")
}

// ByISBN finds a book by ISBN (any form NormalizeISBN accepts).
func (c *Client) ByISBN(ctx context.Context, raw string) (*Info, error) {
	isbn, ok := NormalizeISBN(raw)
	if !ok {
		return nil, fmt.Errorf("catalog: invalid ISBN %q", raw)
	}
	key := "isbn:" + isbn
	if v, ok := c.cache.get(key); ok {
		if v == nil {
			return nil, ErrNotFound
		}
		info := *(v.(*Info))
		return &info, nil
	}
	failed := false
	var found *Info
	for _, s := range c.sources {
		info, err := s.byISBN(ctx, isbn)
		switch {
		case err == nil && found == nil:
			found = info
		case err == nil:
			found.CoverKey = info.CoverKey
		case errors.Is(err, ErrNotFound):
		default:
			log.Printf("catalog: %s ISBN %s: %v", s.name(), isbn, err)
			failed = true
		}
		if found != nil && found.CoverKey != "" {
			break // the next catalog is only asked for what is missing
		}
	}
	if found != nil {
		keep := 24 * time.Hour
		if failed && found.CoverKey == "" {
			keep = 10 * time.Minute // the catalog that failed may have the cover
		}
		c.cache.set(key, found, keep)
		cp := *found
		return &cp, nil
	}
	if failed {
		return nil, ErrUnavailable
	}
	c.cache.set(key, nil, time.Hour)
	return nil, ErrNotFound
}

// Search finds books by free text (title, author or both). No match is an empty result.
func (c *Client) Search(ctx context.Context, q string) ([]Info, error) {
	q = strings.Join(strings.Fields(q), " ")
	if len(q) > 200 {
		q = q[:200]
	}
	key := "q:" + strings.ToLower(q)
	if v, ok := c.cache.get(key); ok {
		return append([]Info(nil), v.([]Info)...), nil
	}
	failed := false
	for _, s := range c.sources {
		res, err := s.search(ctx, q)
		if err != nil {
			log.Printf("catalog: %s search: %v", s.name(), err)
			failed = true
			continue
		}
		if len(res) > 0 {
			c.cache.set(key, res, 24*time.Hour)
			return append([]Info(nil), res...), nil
		}
	}
	if failed {
		return nil, ErrUnavailable
	}
	c.cache.set(key, []Info{}, time.Hour)
	return []Info{}, nil
}

// get fetches url and decodes nothing: callers read the body. Non-2xx statuses other than
// 404 are errors; 404 is ErrNotFound.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if c.ua != "" {
		req.Header.Set("User-Agent", c.ua)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

// do sends req. Its errors leave out the request URL, which holds the Google Books API key
// and what the user searched for; neither belongs in the server log.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	resp, err := c.http.Do(req)
	var ue *url.Error
	if errors.As(err, &ue) {
		return nil, fmt.Errorf("%s %s: %w", ue.Op, req.URL.Host, ue.Err)
	}
	return resp, err
}

// --- cache ---

type ttlCache struct {
	mu      sync.Mutex
	max     int
	entries map[string]cacheEntry
}

type cacheEntry struct {
	v       any
	expires time.Time
}

func newTTLCache(max int) *ttlCache { return &ttlCache{max: max, entries: map[string]cacheEntry{}} }

func (c *ttlCache) get(k string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[k]
	if !ok || time.Now().After(e.expires) {
		delete(c.entries, k)
		return nil, false
	}
	return e.v, true
}

func (c *ttlCache) set(k string, v any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.max {
		// Full: drop expired entries, and if that isn't enough, an arbitrary tenth.
		now := time.Now()
		for key, e := range c.entries {
			if now.After(e.expires) {
				delete(c.entries, key)
			}
		}
		for key := range c.entries {
			if len(c.entries) < c.max*9/10 {
				break
			}
			delete(c.entries, key)
		}
	}
	c.entries[k] = cacheEntry{v: v, expires: time.Now().Add(ttl)}
}
