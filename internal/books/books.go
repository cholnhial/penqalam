// Package books is the library API: look books up in the catalogs, add them (from a catalog
// result, or typed in when every catalog is failing), open, refresh and delete them, and
// serve their covers.
package books

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/catalog"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// Catalog is the book lookup the service needs; *catalog.Client implements it.
type Catalog interface {
	ByISBN(ctx context.Context, isbn string) (*catalog.Info, error)
	Search(ctx context.Context, q string) ([]catalog.Info, error)
	Cover(ctx context.Context, src, id, size string) ([]byte, string, error)
}

// CoverColors are muted book-cloth colours for books shown without a cover image.
var CoverColors = []string{"#2B3F6B", "#6B2333", "#3F5A48", "#5A4A3F", "#4A3F6B", "#2F5A5A", "#6B5A23"}

type Service struct {
	store  store
	cat    Catalog
	auth   *auth.Service
	limits *httpx.Limiter
	now    func() time.Time
}

func New(db *sql.DB, cat Catalog, authSvc *auth.Service) *Service {
	return &Service{store: store{db: db}, cat: cat, auth: authSvc, limits: httpx.NewLimiter(), now: time.Now}
}

func (s *Service) Routes(mux *http.ServeMux) {
	user := s.auth.RequireUser
	write := func(h http.HandlerFunc) http.HandlerFunc { return httpx.Guard(s.auth.Origin(), user(h)) }

	mux.HandleFunc("GET /api/catalog/search", user(s.handleSearch))
	mux.HandleFunc("GET /api/catalog/isbn/{isbn}", user(s.handleISBN))
	mux.HandleFunc("GET /api/covers/{src}/{id}", user(s.handleCover))
	mux.HandleFunc("GET /api/books", user(s.handleList))
	mux.HandleFunc("POST /api/books", write(s.handleAdd))
	mux.HandleFunc("GET /api/books/{id}", user(s.handleGet))
	mux.HandleFunc("PUT /api/books/{id}/current", write(s.handleCurrent))
	mux.HandleFunc("POST /api/books/{id}/refresh", write(s.handleRefresh))
	mux.HandleFunc("DELETE /api/books/{id}", write(s.handleDelete))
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

// limit is a per-user rate limit (catalog calls cost the shared API quotas).
func (s *Service) limit(w http.ResponseWriter, r *http.Request, name string, every time.Duration, burst int) bool {
	key := name + "|" + strconv.FormatInt(auth.UserFrom(r.Context()).ID, 10)
	if s.limits.Allow(key, every, burst, s.now()) {
		return true
	}
	httpx.TooMany(w)
	return false
}

func catalogError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "We couldn't find this book in the book catalogs.")
	case errors.Is(err, catalog.ErrUnavailable):
		httpx.Error(w, http.StatusServiceUnavailable, "catalog_unavailable", "Book search isn't working right now.")
	default:
		httpx.Internal(w, "books: catalog", err)
	}
}

// --- catalog ---

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) < 2 {
		httpx.Error(w, http.StatusBadRequest, "query_too_short", "Type at least two letters.")
		return
	}
	if !s.limit(w, r, "search", 2*time.Second, 30) {
		return
	}
	res, err := s.cat.Search(r.Context(), q)
	if err != nil {
		catalogError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"results": res})
}

func (s *Service) handleISBN(w http.ResponseWriter, r *http.Request) {
	isbn, ok := catalog.NormalizeISBN(r.PathValue("isbn"))
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid_isbn", "That isn't a valid ISBN.")
		return
	}
	if !s.limit(w, r, "isbn", 3*time.Second, 20) {
		return
	}
	info, err := s.byISBN(r.Context(), isbn)
	if err != nil {
		catalogError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"info": info})
}

func (s *Service) handleCover(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "cover", 200*time.Millisecond, 120) {
		return
	}
	size := r.URL.Query().Get("size")
	if size == "" {
		size = "M"
	}
	var data []byte
	var ct string
	var err error
	if src, id := r.PathValue("src"), r.PathValue("id"); src == "kd" {
		data, err = s.store.kindleCover(r.Context(), id)
		ct = "image/jpeg" // checked when it came in; there is one size
	} else {
		data, ct, err = s.cat.Cover(r.Context(), src, id, size)
	}
	switch {
	case errors.Is(err, errNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "No cover.")
		return
	case errors.Is(err, catalog.ErrBadCover):
		httpx.Error(w, http.StatusBadRequest, "bad_cover", "Unknown cover.")
		return
	case errors.Is(err, catalog.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "No cover.")
		return
	case err != nil:
		httpx.Error(w, http.StatusBadGateway, "catalog_unavailable", "The cover couldn't be loaded.")
		return
	}
	w.Header().Set("Content-Type", ct)
	// Covers for a given id never change; private because the endpoint needs a session.
	w.Header().Set("Cache-Control", "private, max-age=2592000, immutable")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// --- library ---

func (s *Service) handleList(w http.ResponseWriter, r *http.Request) {
	books, err := s.store.list(r.Context(), auth.UserFrom(r.Context()).ID)
	if err != nil {
		httpx.Internal(w, "books: list", err)
		return
	}
	var cont *Book
	for i := range books {
		if books[i].Current {
			cont = &books[i]
			break
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"books": books, "continue": cont})
}

type addRequest struct {
	Info   *catalog.Info `json:"info"`
	Manual *struct {
		Title  string `json:"title"`
		Author string `json:"author"`
		ISBN   string `json:"isbn"`
	} `json:"manual"`
}

func (s *Service) handleAdd(w http.ResponseWriter, r *http.Request) {
	var in addRequest
	if !httpx.Decode(w, r, &in) {
		return
	}
	var nb newBook
	switch {
	case in.Info != nil:
		info, msg := cleanInfo(*in.Info)
		if msg != "" {
			httpx.Error(w, http.StatusBadRequest, "invalid_book", msg)
			return
		}
		nb.info = info
	case in.Manual != nil:
		title := clean(in.Manual.Title, 300)
		if title == "" {
			httpx.Error(w, http.StatusBadRequest, "invalid_book", "Enter the book's title.")
			return
		}
		nb.info = catalog.Info{Title: title, Source: "manual", Authors: []string{}}
		if a := clean(in.Manual.Author, 200); a != "" {
			nb.info.Authors = []string{a}
		}
		if strings.TrimSpace(in.Manual.ISBN) != "" {
			isbn, ok := catalog.NormalizeISBN(in.Manual.ISBN)
			if !ok {
				httpx.Error(w, http.StatusBadRequest, "invalid_isbn", "That isn't a valid ISBN.")
				return
			}
			nb.info.ISBN = isbn
		}
		nb.infoMissing = true
	default:
		httpx.Error(w, http.StatusBadRequest, "invalid_book", "Choose a book to add.")
		return
	}
	nb.color = CoverColors[rand.IntN(len(CoverColors))]

	ctx := r.Context()
	u := auth.UserFrom(ctx)
	if b, err := s.store.existing(ctx, u.ID, nb.info.ISBN, nb.info.Source, nb.info.SourceID); err == nil {
		alreadyAdded(w, b)
		return
	} else if !errors.Is(err, errNotFound) {
		httpx.Internal(w, "books: find existing", err)
		return
	}
	id, err := s.store.insert(ctx, u.ID, nb, s.now())
	if isUniqueViolation(err) { // added a moment ago by another request
		if b, err := s.store.existing(ctx, u.ID, nb.info.ISBN, nb.info.Source, nb.info.SourceID); err == nil {
			alreadyAdded(w, b)
			return
		}
	}
	if err != nil {
		httpx.Internal(w, "books: add", err)
		return
	}
	b, err := s.store.get(ctx, u.ID, id)
	if err != nil {
		httpx.Internal(w, "books: get new", err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"book": b})
}

func alreadyAdded(w http.ResponseWriter, b *Book) {
	httpx.JSON(w, http.StatusConflict, map[string]any{
		"error": "already_added", "message": "This book is already in your library.", "book": b,
	})
}

func (s *Service) bookFromPath(w http.ResponseWriter, r *http.Request) (*Book, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return nil, false
	}
	b, err := s.store.get(r.Context(), auth.UserFrom(r.Context()).ID, id)
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return nil, false
	}
	if err != nil {
		httpx.Internal(w, "books: get", err)
		return nil, false
	}
	return b, true
}

func (s *Service) handleCurrent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err == nil {
		err = s.store.makeCurrent(r.Context(), auth.UserFrom(r.Context()).ID, id)
	} else {
		err = errNotFound
	}
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return
	}
	if err != nil {
		httpx.Internal(w, "books: make current", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleGet records browsing history for the library's sort order.
func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	b, ok := s.bookFromPath(w, r)
	if !ok {
		return
	}
	now := s.now()
	if err := s.store.markOpened(r.Context(), auth.UserFrom(r.Context()).ID, b.ID, now); err != nil {
		httpx.Internal(w, "books: mark opened", err)
		return
	}
	b.LastOpenedAt = now.Unix()
	httpx.JSON(w, http.StatusOK, map[string]any{"book": b})
}

// lookup finds a book in the catalogs: by ISBN when known, otherwise by title and first author.
// A long title ("Deep Work: Rules for … (A Series Book 1)") is tried in full, then by its first
// part, and the closest result wins. A book found by part of its title keeps its own.
func (s *Service) lookup(ctx context.Context, b *Book) (*catalog.Info, error) {
	if b.ISBN != "" {
		return s.byISBN(ctx, b.ISBN)
	}
	titles := []string{b.Title}
	if short := shortTitle(b.Title); short != b.Title {
		titles = append(titles, short)
	}
	names := strings.Join(b.Authors, ", ")
	var best *catalog.Info
	bestRank, failed := 0, false
	for _, title := range titles {
		q := title
		if len(b.Authors) > 0 {
			q += " " + firstAuthor(b.Authors[0])
		}
		res, err := s.cat.Search(ctx, q)
		if err != nil && !errors.Is(err, catalog.ErrNotFound) {
			if !errors.Is(err, catalog.ErrUnavailable) {
				return nil, err
			}
			failed = true // the shorter title may still be found
		}
		for i := range res {
			if r := closeness(b.Title, names, &res[i]); r > bestRank {
				best, bestRank = &res[i], r
			}
		}
		if bestRank >= rankSubtitle+rankExact { // with a cover
			break
		}
	}
	switch {
	case best == nil && failed:
		return nil, catalog.ErrUnavailable
	case best == nil:
		return nil, catalog.ErrNotFound
	}
	if bestRank >= rankOtherSubtitle && bestRank < rankShort {
		best.ISBN = "" // another edition, perhaps: its cover will do, its number won't
	}
	if !sameTitle(best.Title, b.Title) {
		best.Title = b.Title
	}
	s.findCover(ctx, best)
	return best, nil
}

func (s *Service) byISBN(ctx context.Context, isbn string) (*catalog.Info, error) {
	info, err := s.cat.ByISBN(ctx, isbn)
	if err == nil {
		s.findCover(ctx, info)
	}
	return info, err
}

// findCover gives a book found without a cover the one of another edition, if there is one: the
// same title, by the same author. Failing is fine; the book is still found.
func (s *Service) findCover(ctx context.Context, in *catalog.Info) {
	if in.CoverKey != "" || len(in.Authors) == 0 {
		return
	}
	if in.ISBN != "" { // another catalog may know this very edition
		if same, err := s.cat.ByISBN(ctx, in.ISBN); err == nil && same.CoverKey != "" {
			in.CoverKey = same.CoverKey
			return
		}
	}
	// By surname: catalogs spell first names differently (Jon, Joe and John Bentley).
	name := strings.Fields(firstAuthor(in.Authors[0]))
	if len(name) == 0 {
		return
	}
	res, err := s.cat.Search(ctx, shortTitle(in.Title)+" "+name[len(name)-1])
	if err != nil {
		return
	}
	best := 0
	for i := range res {
		if res[i].CoverKey == "" || len(res[i].Authors) == 0 {
			continue
		}
		if r := closeness(in.Title, strings.Join(in.Authors, ", "), &res[i]); r >= rankShort && r > best {
			best, in.CoverKey = r, res[i].CoverKey
		}
	}
}

// How well a catalog's book fits, from "no" (0) up; closeness adds to it for a cover.
const (
	rankOtherAuthor   = 1 // the same title; the reader may have mistyped the author
	rankOtherSubtitle = 2 // the same main title and author, sold with another subtitle
	rankShort         = 4 // the same main title; one of the two has no subtitle
	rankSubtitle      = 6
	rankExact         = 8
)

func closeness(title, authors string, in *catalog.Info) int {
	rank := 0
	switch {
	case in.EditionTitle != "" && !sameTitle(in.EditionTitle, in.Title) && SameAuthor(in.Authors, authors) && SameTitle(in.EditionTitle, title):
		rank = rankShort // a translation: the work goes by another title
	case !SameAuthor(in.Authors, authors):
		if sameTitle(in.Title, title) {
			return rankOtherAuthor
		}
		return 0
	case sameTitle(in.Title, title):
		rank = rankExact
	case in.Subtitle != "" && sameTitle(in.Title+" "+in.Subtitle, title):
		rank = rankSubtitle
	case !SameTitle(in.Title, title):
		return 0
	case in.Subtitle != "" && !sameTitle(shortTitle(title), title) && otherSubtitle(title, in.Subtitle):
		if authors == "" {
			return 0
		}
		rank = rankOtherSubtitle
	default:
		rank = rankShort
	}
	switch {
	case in.CoverKey == "":
	case rank >= rankShort:
		rank += rankExact // a book the reader can recognise beats a closer title without a cover
	default:
		rank++
	}
	return rank
}

// firstAuthor of a Kindle author line: "Gene Kim, Jez Humble, and Nicole Forsgren".
func firstAuthor(s string) string {
	for _, sep := range []string{", ", " and ", " & "} {
		s, _, _ = strings.Cut(s, sep)
	}
	return s
}

// FillInfo looks up a book whose info is missing and fills it in, as Refresh does.
func (s *Service) FillInfo(ctx context.Context, userID, id int64) error {
	b, err := s.store.get(ctx, userID, id)
	if err != nil {
		return err
	}
	info, err := s.lookup(ctx, b)
	if err != nil {
		return err
	}
	if !SameAuthor(info.Authors, strings.Join(b.Authors, ", ")) {
		return catalog.ErrNotFound // nobody is there to notice another author's book of the same name
	}
	info.Title = b.Title // as the reader knows it; catalogs vary in spelling and case
	fresh, msg := cleanInfo(*info)
	if msg != "" {
		return errors.New("books: " + msg)
	}
	return s.store.fillInfo(ctx, userID, id, fresh, s.now())
}

// handleRefresh looks the book up again.
func (s *Service) handleRefresh(w http.ResponseWriter, r *http.Request) {
	b, ok := s.bookFromPath(w, r)
	if !ok {
		return
	}
	if !s.limit(w, r, "refresh", 6*time.Second, 10) {
		return
	}
	ctx := r.Context()
	info, err := s.lookup(ctx, b)
	if err != nil {
		if errors.Is(err, catalog.ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "not_found", "We still couldn't find this book in the book catalogs.")
			return
		}
		catalogError(w, err)
		return
	}
	fresh, msg := cleanInfo(*info)
	if msg != "" {
		httpx.Error(w, http.StatusBadGateway, "catalog_unavailable", "The book catalog sent something we couldn't use.")
		return
	}
	u := auth.UserFrom(ctx)
	if err := s.store.fillInfo(ctx, u.ID, b.ID, fresh, s.now()); err != nil {
		httpx.Internal(w, "books: refresh", err)
		return
	}
	nb, err := s.store.get(ctx, u.ID, b.ID)
	if err != nil {
		httpx.Internal(w, "books: get refreshed", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"book": nb})
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	b, ok := s.bookFromPath(w, r)
	if !ok {
		return
	}
	if err := s.store.delete(r.Context(), auth.UserFrom(r.Context()).ID, b.ID); err != nil && !errors.Is(err, errNotFound) {
		httpx.Internal(w, "books: delete", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- validation ---

var sourceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{0,64}$`)

// cleanInfo checks a catalog result sent back by the browser (it is the user's own library, but
// the values still have to be sane) and trims it.
func cleanInfo(in catalog.Info) (catalog.Info, string) {
	out := catalog.Info{
		Title:     clean(in.Title, 300),
		Subtitle:  clean(in.Subtitle, 300),
		Publisher: clean(in.Publisher, 200),
		Published: clean(in.Published, 50),
		Source:    in.Source,
		SourceID:  in.SourceID,
		CoverKey:  in.CoverKey,
		Authors:   []string{},
	}
	if out.Title == "" {
		return out, "The book has no title."
	}
	for _, a := range in.Authors {
		if a = clean(a, 200); a != "" && len(out.Authors) < 10 {
			out.Authors = append(out.Authors, a)
		}
	}
	if in.ISBN != "" {
		isbn, ok := catalog.NormalizeISBN(in.ISBN)
		if !ok {
			return out, "The book's ISBN isn't valid."
		}
		out.ISBN = isbn
	}
	if in.PageCount > 0 && in.PageCount < 100000 {
		out.PageCount = in.PageCount
	}
	if in.Source != "openlibrary" && in.Source != "googlebooks" {
		return out, "Unknown book catalog."
	}
	if !sourceIDPattern.MatchString(in.SourceID) {
		return out, "Unknown book record."
	}
	if in.CoverKey != "" && !catalog.ValidCoverKey(in.CoverKey) { // either catalog's: one may lend the other a cover
		return out, "Unknown cover."
	}
	return out, ""
}

// clean trims, collapses whitespace, drops control characters and caps the length in runes.
func clean(s string, max int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return s
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// sameTitle compares titles loosely: case, punctuation and a leading article don't matter.
func sameTitle(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimSpace(nonWord.ReplaceAllString(strings.ToLower(s), " "))
		for _, art := range []string{"the ", "a ", "an "} {
			s = strings.TrimPrefix(s, art)
		}
		return strings.ReplaceAll(s, "isation", "ization")
	}
	return norm(a) != "" && norm(a) == norm(b)
}

var editionEnd = regexp.MustCompile(`(?i),? +(\d+(st|nd|rd|th)|second|third|revised) edition$`)

// shortTitle is the part of a title before its subtitle, series or edition.
func shortTitle(s string) string {
	short := s
	if i := strings.IndexAny(s, ":("); i > 0 {
		short = s[:i]
	}
	for _, dash := range []string{" – ", " — ", " - "} {
		short, _, _ = strings.Cut(short, dash)
	}
	if short = strings.TrimSpace(editionEnd.ReplaceAllString(strings.TrimSpace(short), "")); short != "" {
		return short
	}
	return s
}

// otherSubtitle: the title has a subtitle, and the catalog's book has a different one. Either may
// be the longer one.
func otherSubtitle(title, subtitle string) bool {
	_, ours, _ := strings.Cut(title, ":")
	a, b := letters(ours), letters(subtitle)
	return a != "" && b != "" && !strings.HasPrefix(a, b) && !strings.HasPrefix(b, a)
}

func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// ExactTitle ignores only case, punctuation and a leading article.
func ExactTitle(a, b string) bool { return sameTitle(a, b) }

// SameAuthor: the surname of one of the authors is among the names in the other list ("Cal
// Newport" and "Newport, Cal"), or one of the two isn't known.
func SameAuthor(authors []string, names string) bool {
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
	}
	other := words(names)
	known := false
	for _, author := range authors {
		if w := words(author); len(w) > 0 {
			known = true
			if slices.Contains(other, w[len(w)-1]) {
				return true
			}
		}
	}
	return !known || len(other) == 0
}

// SameTitle is sameTitle that also lets one of the two carry a subtitle or series the other
// lacks. Two different subtitles don't match.
func SameTitle(a, b string) bool {
	return sameTitle(a, b) || sameTitle(shortTitle(a), b) || sameTitle(a, shortTitle(b))
}
