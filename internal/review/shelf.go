package review

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/httpx"
)

// holdingDays: an idea whose next review is at least this far off is one the reader is holding on
// to. A missed idea stops holding by itself, as it comes back within days.
const holdingDays = 21

// bookStatus is how a book in review, or one with ideas from an earlier time, is going.
type bookStatus struct {
	BookID   int64 `json:"bookId"`
	InReview bool  `json:"inReview"`
	Reading  bool  `json:"reading"` // the current book, which gets the most new questions
	Waiting  int   `json:"waiting"` // highlights the AI hasn't looked at yet
	Ready    int   `json:"ready"`   // ideas never asked about
	Ideas    int   `json:"ideas"`   // ideas asked about
	Holding  int   `json:"holding"` // of those
	Stopped  int   `json:"stopped"` // ideas the reader asked not to be asked about
}

type stoppedIdea struct {
	IdeaID     int64  `json:"ideaId"`
	Passage    string `json:"passage"`
	PageNumber string `json:"pageNumber"`
}

// shelf leaves out ideas waiting for another question in place of one the reader called bad.
func (s store) shelf(ctx context.Context, userID int64) ([]bookStatus, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, r.book_id IS NOT NULL,
			count(h.id) - count(i.id),
			COALESCE(sum(i.status = 'active' AND i.source_hash <> '' AND i.card = ''), 0),
			COALESCE(sum(i.status = 'active' AND i.source_hash <> '' AND i.card <> ''), 0),
			COALESCE(sum(i.status = 'active' AND i.source_hash <> '' AND i.card <> '' AND json_extract(NULLIF(i.card, ''), '$.ScheduledDays') >= ?), 0),
			COALESCE(sum(i.status = 'dropped'), 0)
		FROM books b
		LEFT JOIN review_books r ON r.book_id = b.id AND r.user_id = b.user_id
		LEFT JOIN highlights h ON h.book_id = b.id
		LEFT JOIN review_ideas i ON i.highlight_id = h.id
		WHERE b.user_id = ?
		GROUP BY b.id
		HAVING r.book_id IS NOT NULL OR count(i.id) > 0
		ORDER BY b.id`, holdingDays, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []bookStatus{}
	for rows.Next() {
		var b bookStatus
		if err := rows.Scan(&b.BookID, &b.InReview, &b.Waiting, &b.Ready, &b.Ideas, &b.Holding, &b.Stopped); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// stopped lists the ideas in a book the reader asked not to be asked about, newest highlight first.
func (s store) stopped(ctx context.Context, userID, bookID int64) ([]stoppedIdea, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM books WHERE id = ? AND user_id = ?`, bookID, userID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, h.text, h.page_number FROM review_ideas i JOIN highlights h ON h.id = i.highlight_id
		WHERE i.user_id = ? AND i.book_id = ? AND i.status = 'dropped'
		ORDER BY h.created_at DESC, h.id DESC`, userID, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []stoppedIdea{}
	for rows.Next() {
		var i stoppedIdea
		if err := rows.Scan(&i.IdeaID, &i.Passage, &i.PageNumber); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (s *Service) handleShelf(w http.ResponseWriter, r *http.Request) {
	u := auth.UserFrom(r.Context())
	s.prepareIfNeeded(r.Context(), u.ID)
	preparing := s.preparing(u.ID) // before looking, so ideas ready since aren't missed
	books, err := s.store.shelf(r.Context(), u.ID)
	if err != nil {
		httpx.Internal(w, "review: shelf", err)
		return
	}
	turn, err := s.store.turns(r.Context(), u.ID, s.now())
	if err != nil {
		httpx.Internal(w, "review: turns", err)
		return
	}
	for i := range books {
		books[i].Reading = books[i].InReview && books[i].BookID == turn.current
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"books": books, "preparing": preparing, "failed": s.failed(u.ID)})
}

func (s *Service) handleStopped(w http.ResponseWriter, r *http.Request) {
	ideas, err := s.store.stopped(r.Context(), auth.UserFrom(r.Context()).ID, pathID(r))
	if err != nil {
		fail(w, "stopped", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"ideas": ideas})
}
