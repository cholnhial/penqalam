package highlights

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

const (
	maxQuery   = 200
	maxResults = 100
)

// BookRef names the book a search result came from.
type BookRef struct {
	ID      int64    `json:"id"`
	Title   string   `json:"title"`
	Authors []string `json:"authors"`
}

// Result is one highlight found by search, with its book.
type Result struct {
	Highlight
	Book BookRef `json:"book"`
}

// folder makes text comparable the way a reader types it: case aside, and curly quotes (as the
// page readers print them) the same as straight ones (as phones type them).
var folder = strings.NewReplacer("’", "'", "‘", "'", "‛", "'", "“", `"`, "”", `"`, "„", `"`)

func fold(s string) string { return folder.Replace(strings.ToLower(s)) }

// words splits a query into the folded words that must all match.
func words(q string) []string {
	ws := strings.Fields(fold(q))
	slices.Sort(ws)
	return slices.Compact(ws)
}

// matches: every word appears in the highlight, its note, or its book's title or authors.
func matches(r Result, ws []string) bool {
	hay := fold(r.Text + "\n" + r.Note + "\n" + r.Book.Title + "\n" + strings.Join(r.Book.Authors, "\n"))
	for _, w := range ws {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

// search returns the reader's matching highlights, newest first, at most limit, and how many matched.
func (s store) search(ctx context.Context, userID int64, ws []string, limit int) ([]Result, int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT h.id, h.book_id, h.text, h.note, h.page_number, h.engine, h.location, h.color,
		h.created_at, h.updated_at, b.title, b.authors
		FROM highlights h JOIN books b ON b.id = h.book_id AND b.user_id = h.user_id
		WHERE h.user_id = ? ORDER BY h.created_at DESC, h.id DESC`, userID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out, total := []Result{}, 0
	for rows.Next() {
		var r Result
		var authors string
		if err := rows.Scan(&r.ID, &r.BookID, &r.Text, &r.Note, &r.PageNumber, &r.Engine, &r.Location, &r.Color,
			&r.CreatedAt, &r.UpdatedAt, &r.Book.Title, &authors); err != nil {
			return nil, 0, err
		}
		r.Book.ID = r.BookID
		if r.Book.Authors = parseAuthors(authors); r.Book.Authors == nil {
			r.Book.Authors = []string{}
		}
		if !matches(r, ws) {
			continue
		}
		total++
		if len(out) < limit {
			out = append(out, r)
		}
	}
	return out, total, rows.Err()
}

func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > maxQuery {
		httpx.Error(w, http.StatusBadRequest, "invalid", "That search is too long.")
		return
	}
	ws := words(q)
	if len(ws) == 0 {
		httpx.JSON(w, http.StatusOK, map[string]any{"results": []Result{}, "total": 0})
		return
	}
	results, total, err := s.store.search(r.Context(), u.ID, ws, maxResults)
	if err != nil {
		httpx.Internal(w, "highlights: search", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"results": results, "total": total})
}
