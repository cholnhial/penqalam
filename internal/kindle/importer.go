package kindle

import (
	"bytes"
	"errors"
	"image/jpeg"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cholnhial/penqalam/internal/httpx"
)

// settle is how long after a book's last-highlighted day a full read must come before the book
// counts as unchanged. The day has no time or zone, so a later highlight on it looks the same.
const settle = 48 * time.Hour

var asinPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type planBook struct {
	ASIN      string `json:"asin"`
	Annotated string `json:"annotated"`
}

// handlePlan answers which of the reader's Kindle books need reading this time, and
// which covers to send: those of the books read, and any still missing.
func (s *Service) handlePlan(w http.ResponseWriter, r *http.Request, u reader) {
	var in struct {
		Books []planBook `json:"books"`
		All   bool       `json:"all"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if len(in.Books) > maxBooks {
		httpx.Error(w, http.StatusBadRequest, "invalid", "Too many books at once.")
		return
	}
	if in.All {
		if err := s.store.bringBack(r.Context(), u.id, in.Books); err != nil {
			httpx.Internal(w, "kindle: bring back", err)
			return
		}
	}
	seen, removed, err := s.store.readBooks(r.Context(), u.id)
	if err != nil {
		httpx.Internal(w, "kindle: plan", err)
		return
	}
	covered, err := s.store.covered(r.Context(), u.id)
	if err != nil {
		httpx.Internal(w, "kindle: plan covers", err)
		return
	}
	read, covers := []string{}, []string{}
	for _, b := range in.Books {
		if !asinPattern.MatchString(b.ASIN) || removed[b.ASIN] {
			continue
		}
		last, ok := seen[b.ASIN]
		again := in.All || !ok || !unchanged(last, clean(b.Annotated, 100))
		if again {
			read = append(read, b.ASIN)
		}
		if again || !covered[b.ASIN] {
			covers = append(covers, b.ASIN)
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"read": read, "covers": covers})
}

// unchanged: nothing can have been highlighted since the last full read.
func unchanged(last bookRead, annotated string) bool {
	if annotated == "" || annotated != last.annotated {
		return false
	}
	day, ok := parseDay(annotated)
	if !ok {
		day = last.seenAt // a language we can't read: count from when this date first showed up
	}
	return !last.readAt.Before(day.Add(settle))
}

// parseDay reads Amazon's English dates, "Monday December 21, 2026" or "Monday 21 December 2026".
func parseDay(s string) (time.Time, bool) {
	if first, rest, ok := strings.Cut(s, " "); ok && strings.HasSuffix(strings.TrimSuffix(first, ","), "day") {
		s = rest
	}
	for _, layout := range []string{"January 2, 2006", "2 January 2006", "2 January, 2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

type inHighlight struct {
	ID       string `json:"id"`
	Text     string `json:"text"`
	Note     string `json:"note"`
	Page     string `json:"page"`
	Location int64  `json:"location"`
}

type inBook struct {
	ASIN       string        `json:"asin"`
	Title      string        `json:"title"`
	Author     string        `json:"author"`
	Annotated  string        `json:"annotated"`
	Highlights []inHighlight `json:"highlights"`
	Last       bool          `json:"last"` // the book's final batch: it has now been read in full
}

// result counts what became of a request's highlights. Kept ones were already here.
type result struct {
	NewBook bool `json:"newBook"`
	Added   int  `json:"added"`
	Updated int  `json:"updated"`
	Kept    int  `json:"kept"`
	Removed int  `json:"removed"`
	Skipped int  `json:"skipped"`
}

func (s *Service) handleBook(w http.ResponseWriter, r *http.Request, u reader) {
	var in inBook
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Title, in.Author, in.Annotated = clean(in.Title, 300), clean(in.Author, 200), clean(in.Annotated, 100)
	if !asinPattern.MatchString(in.ASIN) || in.Title == "" || len(in.Highlights) > MaxBatch {
		httpx.Error(w, http.StatusBadRequest, "invalid", "That book couldn't be imported.")
		return
	}
	var good []inHighlight
	skipped := 0
	for _, h := range in.Highlights {
		h.ID, h.Page = strings.TrimSpace(h.ID), clean(h.Page, 20)
		h.Text, h.Note = cut(strings.TrimSpace(h.Text), MaxText), cut(strings.TrimSpace(h.Note), maxNote)
		if h.Text == "" { // a note on its own: the note is the passage
			h.Text, h.Note = h.Note, ""
		}
		if h.ID == "" || len(h.ID) > 200 || h.Text == "" {
			skipped++
			continue
		}
		if h.Location < 0 || h.Location > 1<<31 {
			h.Location = 0
		}
		good = append(good, h)
	}
	in.Highlights = good
	res, err := s.store.importBook(r.Context(), u.id, in, s.now())
	if err != nil {
		httpx.Internal(w, "kindle: import", err)
		return
	}
	res.Skipped = skipped
	if res.NewBook {
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	httpx.JSON(w, http.StatusOK, res)
}

// handleCover takes the cover Kindle shows for a book. It replaces the catalogs' one.
func (s *Service) handleCover(w http.ResponseWriter, r *http.Request, u reader) {
	var in struct {
		ASIN  string `json:"asin"`
		Image []byte `json:"image"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if !asinPattern.MatchString(in.ASIN) || !goodCover(in.Image) {
		httpx.Error(w, http.StatusBadRequest, "invalid", "That cover couldn't be used.")
		return
	}
	err := s.store.setCover(r.Context(), u.id, in.ASIN, in.Image, s.now())
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "That book isn't in the library.")
		return
	}
	if err != nil {
		httpx.Internal(w, "kindle: cover", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// goodCover: a whole JPEG of a sensible size. Amazon's stand-in for no cover is a single pixel.
func goodCover(b []byte) bool {
	if len(b) == 0 || len(b) > maxCover {
		return false
	}
	c, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || min(c.Width, c.Height) < 50 || max(c.Width, c.Height) > 1200 {
		return false
	}
	_, err = jpeg.Decode(bytes.NewReader(b))
	return err == nil
}

func (s *Service) handleDone(w http.ResponseWriter, r *http.Request, u reader) {
	var in struct {
		Books      int64 `json:"books"`
		Highlights int64 `json:"highlights"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := s.store.synced(r.Context(), u.id, max(in.Books, 0), max(in.Highlights, 0), s.now()); err != nil {
		httpx.Internal(w, "kindle: done", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func cut(s string, max int) string {
	if utf8.RuneCountInString(s) > max {
		return string([]rune(s)[:max])
	}
	return s
}

// clean makes one tidy line of s, at most max characters.
func clean(s string, max int) string {
	return cut(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " "), max)
}
