package highlights

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// Export: a book's highlights, or every book's, as Markdown or CSV, downloaded as a file.

// bookInfo is what an export says about a book.
type bookInfo struct {
	ID       int64
	Title    string
	Subtitle string
	Authors  []string
	ISBN     string
}

type bookExport struct {
	Book       bookInfo
	Highlights []Highlight
}

func (s store) bookInfo(ctx context.Context, userID, bookID int64) (bookInfo, error) {
	var b bookInfo
	var authors string
	var isbn sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, title, subtitle, authors, isbn FROM books WHERE id = ? AND user_id = ?`,
		bookID, userID).Scan(&b.ID, &b.Title, &b.Subtitle, &authors, &isbn)
	if errors.Is(err, sql.ErrNoRows) {
		return b, errNotFound
	}
	b.Authors, b.ISBN = parseAuthors(authors), isbn.String
	return b, err
}

// books lists the reader's books that have highlights, by title.
func (s store) books(ctx context.Context, userID int64) ([]bookInfo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, subtitle, authors, isbn FROM books b
		WHERE user_id = ? AND EXISTS (SELECT 1 FROM highlights h WHERE h.book_id = b.id)
		ORDER BY title COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []bookInfo
	for rows.Next() {
		var b bookInfo
		var authors string
		var isbn sql.NullString
		if err := rows.Scan(&b.ID, &b.Title, &b.Subtitle, &authors, &isbn); err != nil {
			return nil, err
		}
		b.Authors, b.ISBN = parseAuthors(authors), isbn.String
		out = append(out, b)
	}
	return out, rows.Err()
}

func parseAuthors(s string) []string {
	var a []string
	if json.Unmarshal([]byte(s), &a) != nil {
		return nil
	}
	return a
}

func (s *Service) handleBookExport(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	format, ok := exportFormat(w, r)
	if !ok {
		return
	}
	bookID, ok := pathID(r)
	var b bookInfo
	err := errNotFound
	if ok {
		b, err = s.store.bookInfo(r.Context(), u.ID, bookID)
	}
	if errors.Is(err, errNotFound) {
		httpx.Error(w, http.StatusNotFound, "not_found", "This book isn't in your library.")
		return
	}
	if err != nil {
		httpx.Internal(w, "highlights: export book", err)
		return
	}
	list, err := s.store.list(r.Context(), u.ID, bookID)
	if err != nil {
		httpx.Internal(w, "highlights: export list", err)
		return
	}
	SortByPage(list)
	books := []bookExport{{Book: b, Highlights: list}}
	name := slug(b.Title, "book") + "-highlights"
	s.sendExport(w, format, books, false, name, b.Title+" highlights")
}

func (s *Service) handleExportAll(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	format, ok := exportFormat(w, r)
	if !ok {
		return
	}
	infos, err := s.store.books(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "highlights: export books", err)
		return
	}
	books := make([]bookExport, 0, len(infos))
	for _, b := range infos {
		list, err := s.store.list(r.Context(), u.ID, b.ID)
		if err != nil {
			httpx.Internal(w, "highlights: export list", err)
			return
		}
		SortByPage(list)
		books = append(books, bookExport{Book: b, Highlights: list})
	}
	name := "penqalam-highlights-" + s.now().UTC().Format("2006-01-02")
	s.sendExport(w, format, books, true, name, name)
}

func exportFormat(w http.ResponseWriter, r *http.Request) (string, bool) {
	f := r.URL.Query().Get("format")
	if f == "" {
		f = "md"
	}
	if f != "md" && f != "csv" {
		httpx.Error(w, http.StatusBadRequest, "invalid", "Export as md or csv.")
		return "", false
	}
	return f, true
}

func (s *Service) sendExport(w http.ResponseWriter, format string, books []bookExport, all bool, ascii, unicodeName string) {
	var body []byte
	var err error
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		body, err = exportCSV(books)
	} else {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		body = exportMarkdown(books, all, s.now())
	}
	if err != nil {
		httpx.Internal(w, "highlights: export csv", err)
		return
	}
	w.Header().Set("Content-Disposition", disposition(ascii+"."+format, slugOf(unicodeName, ascii, false)+"."+format))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// disposition names the download: plain ASCII for old browsers, UTF-8 (RFC 6266) for the rest.
func disposition(ascii, unicodeName string) string {
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, ascii, url.PathEscape(unicodeName))
}

// slug makes an ASCII file name from a title (a–z, 0–9 and dashes), or def when nothing is left.
func slug(s, def string) string { return slugOf(s, def, true) }

// slugOf is slug, keeping letters and digits of any script unless ascii is set.

func slugOf(s, def string, ascii bool) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		ok := r < 128 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
		if !ascii && r >= 128 {
			ok = unicode.IsLetter(r) || unicode.IsDigit(r)
		}
		switch {
		case ok:
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		default:
			dash = true
		}
		if b.Len() >= 80 {
			break
		}
	}
	if b.Len() == 0 {
		return def
	}
	return b.String()
}

// --- Markdown ---

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// hardBreaks keeps a note's or passage's single line breaks (Markdown would join them).
func hardBreaks(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		l = strings.TrimRight(l, " \t")
		if l != "" && i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			l += "  "
		}
		out[i] = l
	}
	return out
}

func writeBook(b *strings.Builder, e bookExport, level string, dated string) {
	fmt.Fprintf(b, "%s %s\n\n", level, e.Book.Title)
	if e.Book.Subtitle != "" {
		fmt.Fprintf(b, "%s\n\n", e.Book.Subtitle)
	}
	if len(e.Book.Authors) > 0 {
		fmt.Fprintf(b, "*by %s*\n\n", strings.Join(e.Book.Authors, ", "))
	}
	b.WriteString(plural(len(e.Highlights), "highlight", "highlights") + dated + "\n")
	for _, h := range e.Highlights {
		b.WriteString("\n---\n\n")
		for _, l := range hardBreaks(strings.Split(strings.ReplaceAll(h.Text, "\r\n", "\n"), "\n")) {
			if l == "" {
				b.WriteString(">\n")
			} else {
				b.WriteString("> " + l + "\n")
			}
		}
		if h.PageNumber != "" {
			p := "p."
			if strings.Contains(h.PageNumber, pageDash) {
				p = "pp."
			}
			fmt.Fprintf(b, "\n— %s %s\n", p, h.PageNumber)
		} else if h.Location > 0 {
			fmt.Fprintf(b, "\n— location %d\n", h.Location)
		}
		if h.Note != "" {
			lines := hardBreaks(strings.Split(strings.ReplaceAll(h.Note, "\r\n", "\n"), "\n"))
			b.WriteString("\nNote: " + strings.Join(lines, "\n") + "\n")
		}
	}
}

func exportMarkdown(books []bookExport, all bool, now time.Time) []byte {
	var b strings.Builder
	date := now.UTC().Format("2 January 2006")
	if !all {
		writeBook(&b, books[0], "#", " · exported from Penqalam on "+date)
		return []byte(b.String())
	}
	n := 0
	for _, e := range books {
		n += len(e.Highlights)
	}
	fmt.Fprintf(&b, "# Penqalam highlights\n\n%s · %s · exported on %s\n",
		plural(len(books), "book", "books"), plural(n, "highlight", "highlights"), date)
	for _, e := range books {
		b.WriteString("\n")
		writeBook(&b, e, "##", "")
	}
	return []byte(b.String())
}

// --- CSV ---

// cell stops a spreadsheet from running a cell as a formula (CSV injection).
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func exportCSV(books []bookExport) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF") // so Excel reads it as UTF-8
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	if err := w.Write([]string{"book", "authors", "isbn", "page", "highlight", "note", "created", "location"}); err != nil {
		return nil, err
	}
	for _, e := range books {
		for _, h := range e.Highlights {
			location := ""
			if h.Location > 0 {
				location = strconv.FormatInt(h.Location, 10)
			}
			row := []string{e.Book.Title, strings.Join(e.Book.Authors, ", "), e.Book.ISBN, h.PageNumber, h.Text, h.Note,
				time.Unix(h.CreatedAt, 0).UTC().Format("2006-01-02"), location}
			for i := range row {
				row[i] = cell(row[i])
			}
			if err := w.Write(row); err != nil {
				return nil, err
			}
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}
