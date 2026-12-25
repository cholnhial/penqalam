package review

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

// look opens Review and lets any preparing finish.
func (h *harness) look() {
	h.t.Helper()
	h.svc.prepareIfNeeded(h.t.Context(), 1)
	h.svc.jobs.Wait()
}

func (h *harness) edit(id int, text string) {
	h.t.Helper()
	if _, err := h.db.Exec(`UPDATE highlights SET text = ? WHERE id = ?`, text, id); err != nil {
		h.t.Fatal(err)
	}
}

func TestAnEditDoesNotSendTheBacklog(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees")
	old := h.highlight(c, b, "The first idea of all")
	h.review(c, b)
	for i := range 90 {
		h.highlight(c, b, fmt.Sprintf("Idea number %d of many", i))
	}
	h.look() // six or more are ready now
	before := h.ai.count("ideas")
	h.edit(old, "The first idea, corrected")
	for range 5 {
		h.look()
	}
	if n := h.ai.count("ideas") - before; n != 1 {
		t.Fatalf("%d calls for one edit", n)
	}
	last := passagesOf(t, h.ai.asked[len(h.ai.asked)-1])
	if len(last) != 1 || last[0].Text != "The first idea, corrected" {
		t.Fatalf("sent %d passages", len(last))
	}
}

func TestOneRefusedPassageDoesNotBlockTheRest(t *testing.T) {
	for name, refusal := range map[string]error{"filtered": decode.ErrFiltered, "cut short": decode.ErrCutShort} {
		h := newHarness(t)
		c := h.signIn("a@example.com")
		b := h.book(c, "War", passages(30, "war")...)
		h.highlight(c, b, "REFUSED words")
		h.ai.set(func(f *fakeAI) {
			f.refuse = func(q decode.Question) error {
				if strings.Contains(q.User, "REFUSED") {
					return refusal
				}
				return nil
			}
		})
		h.review(c, b)
		for range 4 {
			h.later(11 * time.Minute)
			h.look()
		}
		if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'active'`); n < wantReady {
			t.Fatalf("%s: %d ideas", name, n)
		}
		if n := h.count(`SELECT count(*) FROM review_ideas i JOIN highlights h ON h.id = i.highlight_id WHERE i.status = 'skipped' AND h.text LIKE 'REFUSED%'`); n != 1 {
			t.Fatalf("%s: the refused passage isn't skipped", name)
		}
		if n := h.ai.count("ideas"); n > 8 {
			t.Fatalf("%s: took %d calls", name, n)
		}
	}
}

func TestAnOutageSkipsNothing(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", passages(3, "bees")...)
	h.ai.set(func(f *fakeAI) { f.err = fmt.Errorf("%w: couldn't reach OpenRouter", decode.ErrFailed) })
	h.review(c, b)
	for range 9 {
		h.later(11 * time.Minute)
		h.look()
	}
	if n := h.count(`SELECT count(*) FROM review_ideas`); n != 0 {
		t.Fatalf("%d passages settled during an outage", n)
	}
}

func TestPreparingLeavesCallsForMarking(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Scraps")
	for i := range 300 {
		if _, err := h.db.Exec(`INSERT INTO highlights (user_id, book_id, text, created_at, updated_at) VALUES (1, ?, ?, 1, 1)`, b, fmt.Sprintf("fragment %d", i)); err != nil {
			t.Fatal(err)
		}
	}
	h.review(c, b)
	for range 10 {
		h.look()
	}
	if n := h.ai.count("ideas"); n != 10 {
		t.Fatalf("%d calls to prepare in a day", n)
	}
	h.later(24 * time.Hour)
	h.look()
	if n := h.ai.count("ideas"); n <= 10 {
		t.Fatal("nothing prepared the next day")
	}
}

func TestBookTakenOutIsNotSent(t *testing.T) {
	for name, stop := range map[string]func(h *harness, it map[string]any){
		"removed": func(h *harness, _ map[string]any) { h.db.Exec(`DELETE FROM review_books`) },
		"dropped": func(h *harness, _ map[string]any) { h.db.Exec(`UPDATE review_ideas SET status = 'dropped'`) },
	} {
		h, c, it := one(t)
		stop(h, it)
		expect(t, h.answer(c, it, "right they dance", false), 404, "not_found")
		h, c, it = one(t)
		h.mark(c, it, Missed)
		stop(h, it)
		expect(t, h.retry(c, it, map[string]any{"answer": "right they dance"}), 404, "not_found")
		if n := h.ai.count("mark"); n != 0 {
			t.Fatalf("%s: %d answers sent", name, n)
		}
	}
}

// An idea already being learned survives an edit, whatever the AI thinks of the new text.
func TestEditNeverEndsALearnedIdea(t *testing.T) {
	h, c, it := one(t)
	h.answer(c, it, "right they dance", false)
	due := h.count(`SELECT due_at FROM review_ideas`)
	expect(t, h.do("PATCH", "/api/highlights/1", map[string]string{"text": "a fragment"}, c), 200, "")
	for range 3 {
		h.look()
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'active' AND due_at = ` + strconv.Itoa(due)); n != 1 {
		t.Fatal("the idea was dropped or rescheduled")
	}
	if n := h.ai.count("ideas"); n != 2 {
		t.Fatalf("asked %d times", n)
	}
	if last := passagesOf(t, h.ai.asked[len(h.ai.asked)-1]); !last[0].Learning {
		t.Fatal("the AI isn't told to keep it")
	}
	h.later(100 * 24 * time.Hour)
	if n := len(h.session(c, "").list("items")); n != 1 {
		t.Fatalf("%d questions later", n)
	}
}
