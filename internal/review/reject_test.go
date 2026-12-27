package review

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

func (h *harness) reject(c *http.Cookie, it map[string]any) resp {
	h.t.Helper()
	r := h.do("POST", fmt.Sprintf("/api/review/questions/%v/reject", it["questionId"]), nil, c)
	h.svc.jobs.Wait()
	return r
}

// writes makes the AI write these questions, one a call; none left: it keeps nothing.
func (h *harness) writes(questions ...string) (rejected *[][]string) {
	rejected = &[][]string{}
	h.ai.set(func(f *fakeAI) {
		f.asked = nil
		f.reply = func(q decode.Question) string {
			if q.Name != "ideas" {
				return toJSON(map[string]any{"mark": "got_it", "feedback": "F", "next_question": "Later?"})
			}
			items := []map[string]any{}
			for _, p := range passagesOf(h.t, q) {
				*rejected = append(*rejected, p.Rejected)
				if p.Learning {
					h.t.Errorf("%q must not have to be kept", p.Text)
				}
				it := map[string]any{"n": p.N, "keep": len(questions) > 0, "idea": "I", "points": []string{}, "words_to_hide": []string{}, "question": ""}
				if len(questions) > 0 {
					it["question"], questions = questions[0], questions[1:]
				}
				items = append(items, it)
			}
			return toJSON(map[string]any{"items": items})
		}
	})
	return rejected
}

func asks(items []map[string]any) (out []string) {
	for _, it := range items {
		out = append(out, it["question"].(string))
	}
	return out
}

func TestRejectANewQuestion(t *testing.T) {
	h, c, it := one(t)
	shown := h.writes("Better?")
	expect(t, h.do("POST", fmt.Sprintf("/api/review/questions/%v/answer", it["questionId"]), map[string]any{"answer": "x"}, c), 200, "")
	expect(t, h.reject(c, it), 200, "")
	if n := h.count(`SELECT count(*) FROM review_marks`); n != 0 {
		t.Fatalf("%d marks left", n)
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE card = '' AND due_at = 0 AND status = 'active'`); n != 1 {
		t.Fatal("it should be new again")
	}
	if len(*shown) != 1 || !slices.Equal((*shown)[0], []string{it["question"].(string)}) {
		t.Fatalf("the AI was shown %v", *shown)
	}
	if got := h.session(c, ""); len(got.list("items")) != 0 || got.body["doneToday"] != 0.0 {
		t.Fatalf("today: %v", got.body)
	}
	expect(t, h.reject(c, it), 404, "not_found") // twice
	expect(t, h.mark(c, it, GotIt), 404, "not_found")
	h.later(24 * time.Hour)
	if got := asks(h.session(c, "").list("items")); !slices.Equal(got, []string{"Better?"}) {
		t.Fatalf("tomorrow: %v", got)
	}
}

func TestRejectAnIdeaBeingLearned(t *testing.T) {
	h, c, it := one(t)
	h.seen(int64(it["ideaId"].(float64)), 30)
	before, _ := h.card(it["ideaId"])
	expect(t, h.mark(c, it, GotIt), 200, "")
	h.writes("Better?")
	expect(t, h.reject(c, it), 200, "")
	after, due := h.card(it["ideaId"])
	if after.Stability != before.Stability || !after.LastReview.Equal(before.LastReview) {
		t.Fatalf("schedule: %+v, was %+v", after, before)
	}
	if want := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC); !due.Equal(want) {
		t.Fatalf("overdue already, so tomorrow: %v", due)
	}
	if n := len(h.session(c, "").list("items")); n != 0 {
		t.Fatalf("%d asked today", n)
	}
	h.later(24 * time.Hour)
	if got := asks(h.session(c, "").list("items")); !slices.Equal(got, []string{"Better?"}) {
		t.Fatalf("tomorrow: %v", got)
	}
}

func TestRejectInPractice(t *testing.T) {
	h, c, b := known(t, 2)
	it := h.bookSession(c, b)[0]
	_, due := h.card(it["ideaId"])
	h.writes("Better?")
	expect(t, h.practise(c, it, map[string]any{"answer": "x"}), 200, "")
	expect(t, h.reject(c, it), 200, "")
	if _, now := h.card(it["ideaId"]); !now.Equal(due) {
		t.Fatalf("due %v, was %v", now, due)
	}
	if got := asks(h.bookSession(c, b)); !slices.Contains(got, "Better?") || slices.Contains(got, it["question"].(string)) {
		t.Fatalf("practice asks %v", got)
	}
}

// Until there's another question the idea isn't asked, anywhere.
func TestRejectedIsNeverAsked(t *testing.T) {
	h, c, it := one(t)
	h.settings(c, map[string]any{"timeZone": "UTC", "emailOn": true, "hour": 8})
	h.ai.set(func(f *fakeAI) { f.err = fmt.Errorf("down") })
	expect(t, h.reject(c, it), 200, "")
	h.later(24 * time.Hour)
	h.round()
	if n := len(h.session(c, "").list("items")) + len(h.bookSession(c, 1)) + len(h.post.sent); n != 0 {
		t.Fatalf("asked %d times", n)
	}
}

func TestRejectGivesUp(t *testing.T) {
	h, c, it := one(t)
	h.writes("Second?", "Third?", "Fourth?")
	for n := range 3 {
		r := h.reject(c, it)
		expect(t, r, 200, "")
		if r.body["stopped"] != (n == 2) {
			t.Fatalf("rejection %d: %v", n+1, r.body)
		}
		if list := h.bookSession(c, 1); len(list) > 0 {
			it = list[0]
		}
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'skipped'`); n != 1 {
		t.Fatal("after three, the idea should be dropped")
	}
	h, c, it = one(t)
	h.writes(it["question"].(string)) // the same again is no question
	expect(t, h.reject(c, it), 200, "")
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'skipped'`); n != 1 {
		t.Fatal("no other question: the idea should be dropped")
	}
}

func TestRejectOnlyOnesOwnAndLatest(t *testing.T) {
	h, c, it := one(t)
	expect(t, h.reject(h.signIn("b@example.com"), it), 404, "not_found")
	expect(t, h.mark(c, it, GotIt), 200, "")
	h.later(4 * 24 * time.Hour)
	expect(t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
	expect(t, h.reject(c, it), 409, "answered") // one answered since
}

// The page was open while the question was made again: the new one has nothing to do with it.
func TestRejectFromAnOldPage(t *testing.T) {
	h, c, it := one(t)
	h.madeOld()
	h.writes("Remade?")
	h.look()
	expect(t, h.mark(c, it, Missed), 200, "")
	h.writes()
	expect(t, h.reject(c, it), 200, "")
	if n := h.ai.count("ideas"); n != 0 {
		t.Fatalf("it has another question, yet %d calls", n)
	}
	h.later(24 * time.Hour)
	if got := asks(h.session(c, "").list("items")); !slices.Equal(got, []string{"Remade?"}) {
		t.Fatalf("tomorrow: %v", got)
	}
}

// Forgotten in practice, so back tomorrow; rejecting another day's question mustn't lose that.
func TestRejectKeepsWhenItsDue(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	h.say(c, it, Missed)
	_, due := h.card(it["ideaId"])
	h.writes("Better?")
	expect(t, h.reject(c, it), 200, "")
	if _, now := h.card(it["ideaId"]); !now.Equal(due) {
		t.Fatalf("due %v, was %v", now, due)
	}
}

// Once it has a fair question, an idea being learned is as safe from an edit as any other.
func TestEditAfterRejecting(t *testing.T) {
	h, c, it := one(t)
	h.seen(int64(it["ideaId"].(float64)), 30)
	h.writes("Better?")
	expect(t, h.reject(c, it), 200, "")
	var learning bool
	h.ai.set(func(f *fakeAI) {
		f.reply = func(q decode.Question) string {
			learning = passagesOf(t, q)[0].Learning
			return toJSON(map[string]any{"items": []map[string]any{{"n": 1, "keep": false}}})
		}
	})
	h.db.Exec(`UPDATE highlights SET text = text || ' Edited.'`)
	h.look()
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'active'`); n != 1 || !learning {
		t.Fatalf("kept %d, always_keep %v", n, learning)
	}
}

func TestShelfLeavesOutRejected(t *testing.T) {
	h, c, it := one(t)
	h.ai.set(func(f *fakeAI) { f.err = fmt.Errorf("down") })
	expect(t, h.reject(c, it), 200, "")
	wantBook(t, h.shelf(c)[1], true, 0, 0, 0, 0, 0)
}
