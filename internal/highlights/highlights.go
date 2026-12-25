// Package highlights keeps the passages a reader highlights on captured pages: the text and the
// page it came from, per book. Pages themselves (photo, text) aren't kept (Chol, Stage 3b).
package highlights

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/httpx"
)

const (
	MaxText = 20000 // a passage can run over several pages
	MaxNote = 5000
	MaxPage = 41 // two page numbers and a dash

	// maxBody fits MaxText of any script, with room for JSON.
	maxBody = 96 << 10
)

// pageDash joins the first and last page of a highlight that spans pages ("135–136").
const pageDash = "–"

// Highlight is one saved passage, as the API returns it.
type Highlight struct {
	ID         int64  `json:"id"`
	BookID     int64  `json:"bookId"`
	Text       string `json:"text"`
	Note       string `json:"note"`
	PageNumber string `json:"pageNumber"` // as printed; "135–136" when it spans pages
	Engine     string `json:"engine"`
	Location   int64  `json:"location"` // Kindle's place in the book; 0 when there is none
	Color      string `json:"color"`    // the highlighter's, when lifted off a marked page; else ""
	CreatedAt  int64  `json:"createdAt"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type Service struct {
	store  store
	auth   *auth.Service
	limits *httpx.Limiter
	now    func() time.Time
}

func New(db *sql.DB, authSvc *auth.Service) *Service {
	return &Service{store: store{db: db}, auth: authSvc, limits: httpx.NewLimiter(), now: time.Now}
}

func (s *Service) Routes(mux *http.ServeMux) {
	user := s.auth.RequireUser
	write := func(h http.HandlerFunc) http.HandlerFunc { return httpx.GuardLimit(s.auth.Origin(), maxBody, user(h)) }
	mux.HandleFunc("GET /api/books/{id}/highlights", user(s.handleList))
	mux.HandleFunc("GET /api/highlights/search", user(s.handleSearch))
	mux.HandleFunc("GET /api/books/{id}/export", user(s.handleBookExport))
	mux.HandleFunc("GET /api/export", user(s.handleExportAll))
	mux.HandleFunc("POST /api/books/{id}/highlights", write(s.handleAdd))
	mux.HandleFunc("PATCH /api/highlights/{id}", write(s.handlePatch))
	mux.HandleFunc("DELETE /api/highlights/{id}", write(s.handleDelete))
}

// RunCleanup forgets idle rate-limit buckets until ctx ends.
func (s *Service) RunCleanup(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.limits.Prune(s.now().Add(-time.Hour))
		}
	}
}

// allowWrite: 120 changes a minute per reader, plenty for highlighting and adjusting by hand.
func (s *Service) allowWrite(w http.ResponseWriter, userID int64) bool {
	if s.limits.Allow(fmt.Sprintf("hl|%d", userID), 500*time.Millisecond, 120, s.now()) {
		return true
	}
	httpx.TooMany(w)
	return false
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	bookID, ok := pathID(r)
	if !ok || !s.store.ownsBook(r.Context(), u.ID, bookID) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return
	}
	list, err := s.store.list(r.Context(), u.ID, bookID)
	if err != nil {
		httpx.Internal(w, "highlights: list", err)
		return
	}
	SortByPage(list)
	httpx.JSON(w, http.StatusOK, map[string]any{"highlights": list})
}

type addRequest struct {
	Text       string `json:"text"`
	PageNumber string `json:"pageNumber"`
	Engine     string `json:"engine"`
	Color      string `json:"color"`
}

// clean checks and tidies the text fields; it returns a message for the reader when one is wrong.
func cleanText(text string) (string, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "A highlight needs some text."
	}
	if utf8.RuneCountInString(text) > MaxText {
		return "", "That highlight is too long to save."
	}
	return text, ""
}

func cleanPage(p string) (string, string) {
	p = strings.TrimSpace(p)
	if utf8.RuneCountInString(p) > MaxPage {
		return "", "That page number is too long."
	}
	return p, ""
}

var engines = []string{"", "openrouter", "openai", "tesseract"} // "openai": highlights read before Stage 3d

func (s *Service) handleAdd(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	bookID, ok := pathID(r)
	if !ok || !s.store.ownsBook(r.Context(), u.ID, bookID) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return
	}
	if !s.allowWrite(w, u.ID) {
		return
	}
	var in addRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	text, problem := cleanText(in.Text)
	if problem == "" {
		in.PageNumber, problem = cleanPage(in.PageNumber)
	}
	if problem == "" && !slices.Contains(engines, in.Engine) {
		problem = "Unknown page reader."
	}
	if problem == "" && in.Color != "" && !slices.Contains(decode.Colours, in.Color) {
		problem = "Unknown highlight colour."
	}
	if problem != "" {
		httpx.Error(w, http.StatusBadRequest, "invalid", problem)
		return
	}
	h, err := s.store.add(r.Context(), u.ID, bookID, Highlight{Text: text, PageNumber: in.PageNumber, Engine: in.Engine, Color: in.Color}, s.now().Unix())
	if err != nil {
		httpx.Internal(w, "highlights: add", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"highlight": h})
}

type patchRequest struct {
	Text       *string `json:"text"`
	PageNumber *string `json:"pageNumber"`
	Note       *string `json:"note"`
}

func (s *Service) handlePatch(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id, ok := pathID(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "This highlight doesn't exist.")
		return
	}
	if !s.allowWrite(w, u.ID) {
		return
	}
	var in patchRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	h, err := s.store.get(r.Context(), u.ID, id)
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This highlight doesn't exist.")
		return
	}
	if err != nil {
		httpx.Internal(w, "highlights: get", err)
		return
	}
	var problem string
	if in.Text != nil {
		h.Text, problem = cleanText(*in.Text)
	}
	if problem == "" && in.PageNumber != nil {
		h.PageNumber, problem = cleanPage(*in.PageNumber)
	}
	if problem == "" && in.Note != nil {
		h.Note = strings.TrimSpace(*in.Note)
		if utf8.RuneCountInString(h.Note) > MaxNote {
			problem = "That note is too long to save."
		}
	}
	if problem != "" {
		httpx.Error(w, http.StatusBadRequest, "invalid", problem)
		return
	}
	h.UpdatedAt = s.now().Unix()
	if err := s.store.update(r.Context(), u.ID, h); err != nil {
		httpx.Internal(w, "highlights: update", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"highlight": h})
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	id, ok := pathID(r)
	if !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "This highlight doesn't exist.")
		return
	}
	if !s.allowWrite(w, u.ID) {
		return
	}
	err := s.store.delete(r.Context(), u.ID, id)
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This highlight doesn't exist.")
		return
	}
	if err != nil {
		httpx.Internal(w, "highlights: delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- order ---

var romans = map[byte]int{'i': 1, 'v': 5, 'x': 10, 'l': 50, 'c': 100, 'd': 500, 'm': 1000}

// roman reads a lower- or upper-case roman numeral; 0 when it isn't one.
func roman(s string) int {
	s = strings.ToLower(s)
	if s == "" || len(s) > 9 {
		return 0
	}
	total := 0
	for i := 0; i < len(s); i++ {
		v, ok := romans[s[i]]
		if !ok {
			return 0
		}
		if i+1 < len(s) && romans[s[i+1]] > v {
			total -= v
		} else {
			total += v
		}
	}
	return total
}

// pageKey orders pages as a book does: front matter (roman numerals), then numbered pages,
// then anything else, then highlights without a page.
func pageKey(p string) (int, int, string) {
	if p == "" {
		return 3, 0, ""
	}
	if n, err := strconv.Atoi(p); err == nil {
		return 1, n, ""
	}
	if n := roman(p); n > 0 {
		return 0, n, ""
	}
	return 2, 0, strings.ToLower(p)
}

// comparePages orders two page numbers. A range goes by its first page, after that page alone,
// then by its last.
func comparePages(a, b string) int {
	firstA, lastA, rangeA := strings.Cut(a, pageDash)
	firstB, lastB, rangeB := strings.Cut(b, pageDash)
	if c := compareKeys(firstA, firstB); c != 0 {
		return c
	}
	switch {
	case rangeA && rangeB:
		return compareKeys(lastA, lastB)
	case rangeA:
		return 1
	case rangeB:
		return -1
	}
	return 0
}

func compareKeys(a, b string) int {
	ga, na, ta := pageKey(a)
	gb, nb, tb := pageKey(b)
	return cmp.Or(cmp.Compare(ga, gb), cmp.Compare(na, nb), strings.Compare(ta, tb))
}

// SortByPage orders highlights by page, then by Kindle location, then by when they were made.
func SortByPage(list []Highlight) {
	slices.SortStableFunc(list, func(a, b Highlight) int {
		if c := comparePages(a.PageNumber, b.PageNumber); c != 0 {
			return c
		}
		switch {
		case a.Location != b.Location: // those without one (0) first, or the order would contradict itself
			return cmp.Compare(a.Location, b.Location)
		case a.CreatedAt != b.CreatedAt:
			return int(a.CreatedAt - b.CreatedAt)
		default:
			return int(a.ID - b.ID)
		}
	})
}
