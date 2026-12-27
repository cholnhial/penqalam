package review

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/settings"
)

func (h *harness) answer(c *http.Cookie, it map[string]any, text string, hinted bool) resp {
	h.t.Helper()
	return h.do("POST", fmt.Sprintf("/api/review/questions/%v/answer", it["questionId"]), map[string]any{"answer": text, "hinted": hinted}, c)
}

// one starts a reader off with one idea, and gives its question.
func one(t *testing.T) (*harness, *http.Cookie, map[string]any) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", "Bees dance to share directions"))
	return h, c, h.session(c, "").list("items")[0]
}

func (h *harness) dueIn() float64 {
	return float64(int64(h.count(`SELECT due_at FROM review_ideas`))-h.svc.now().Unix()) / 86400
}

func TestAnswerMarksAndSchedules(t *testing.T) {
	gaps := map[string]float64{}
	for word, want := range map[string]Mark{"right": GotIt, "half": Partly, "wrong": Missed} {
		h, c, it := one(t)
		r := h.answer(c, it, word+" they dance", false)
		expect(t, r, 200, "")
		if r.body["mark"] != string(want) || r.body["feedback"] != "Because of the passage." {
			t.Fatalf("%s: %v", word, r.body)
		}
		gaps[word] = h.dueIn()
	}
	if gaps["wrong"] != 1 || gaps["right"] <= gaps["half"] || gaps["half"] < 1 {
		t.Fatalf("days until the next review: %v", gaps)
	}
}

func TestAnswerChecked(t *testing.T) {
	h, c, it := one(t)
	expect(t, h.answer(c, it, "  ", false), 400, "invalid")
	expect(t, h.answer(c, it, strings.Repeat("a", 2001), false), 400, "invalid")
	expect(t, h.mark(c, it, "superb"), 400, "invalid")
	if h.ai.count("mark") != 0 {
		t.Fatal("an answer that can't be marked was sent")
	}
}

func TestDoubleSubmitCountsOnce(t *testing.T) {
	h, c, it := one(t)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i] = h.answer(c, it, "right they dance", false).code })
	}
	wg.Wait()
	if codes[0]+codes[1] != 200+409 {
		t.Fatalf("answers %v", codes)
	}
	expect(t, h.answer(c, it, "right again", false), 409, "answered")
	if m, q := h.count(`SELECT count(*) FROM review_marks`), h.count(`SELECT count(*) FROM review_questions`); m != 1 || q != 2 {
		t.Fatalf("%d marks, %d questions", m, q)
	}
}

func TestForgotNeedsNoAI(t *testing.T) {
	h, c, it := one(t)
	expect(t, h.mark(c, it, Missed), 200, "")
	if h.ai.count("mark") != 0 || h.dueIn() != 1 {
		t.Fatalf("%d AI calls, due in %v days", h.ai.count("mark"), h.dueIn())
	}
	// Tomorrow, the same question again.
	h.later(24 * time.Hour)
	again := h.session(c, "").list("items")[0]
	if again["question"] != it["question"] || again["questionId"] == it["questionId"] {
		t.Fatalf("tomorrow: %v", again)
	}
}

func TestHintedRightAnswerIsPartly(t *testing.T) {
	h, c, it := one(t)
	if r := h.answer(c, it, "right they dance", true); r.body["mark"] != "partly" {
		t.Fatalf("hinted: %v", r.body)
	}
}

func TestChangedMarkReschedulesFromBefore(t *testing.T) {
	h, c, it := one(t)
	h.answer(c, it, "right they dance", false)
	want := h.dueIn()

	h, c, it = one(t)
	h.answer(c, it, "wrong", false)
	h.later(time.Minute)
	expect(t, h.mark(c, it, GotIt), 200, "")
	h.later(-time.Minute)
	if got := h.dueIn(); got != want {
		t.Fatalf("due in %v days, want %v", got, want)
	}
	if m := h.count(`SELECT count(*) FROM review_marks WHERE mark = 'got_it'`); m != 1 {
		t.Fatalf("%d right marks", m)
	}
	if q := h.count(`SELECT count(*) FROM review_questions`); q != 2 {
		t.Fatalf("%d questions", q)
	}
	// Once the next question is answered, the old mark is settled.
	h.later(30 * 24 * time.Hour)
	h.mark(c, h.session(c, "").list("items")[0], GotIt)
	expect(t, h.mark(c, it, Missed), 409, "answered")
}

func TestAIDownKeepsTheQuestionOpen(t *testing.T) {
	for _, c := range []struct {
		err  error
		code int
		name string
	}{
		{errors.New("down"), 502, "review_failed"},
		{decode.ErrTimeout, 502, "review_failed"},
		{settings.ErrReviewLimit, 409, "review_limit"},
		{settings.ErrReviewUnavailable, 409, "review_unavailable"},
	} {
		h, cookie, it := one(t)
		h.ai.set(func(f *fakeAI) { f.err = c.err })
		expect(t, h.answer(cookie, it, "right they dance", false), c.code, c.name)
		expect(t, h.mark(cookie, it, GotIt), 200, "")
	}
	// An answer that makes no sense is a failure too, not a miss.
	h, cookie, it := one(t)
	h.ai.set(func(f *fakeAI) {
		f.reply = func(decode.Question) string { return `{"mark":"brilliant","feedback":"","next_question":""}` }
	})
	expect(t, h.answer(cookie, it, "right they dance", false), 502, "review_failed")
}

func TestNextQuestionIsReady(t *testing.T) {
	h, c, it := one(t)
	h.answer(c, it, "right they dance", false)
	h.later(60 * 24 * time.Hour)
	calls := len(h.ai.asked)
	next := h.session(c, "").list("items")[0]
	if next["question"] != "Another way: explain" || next["kind"] != "explain" || len(h.ai.asked) != calls {
		t.Fatalf("next: %v", next)
	}
	// Missing it keeps to the same kind.
	h.answer(c, next, "wrong", false)
	h.later(24 * time.Hour)
	if again := h.session(c, "").list("items")[0]; again["kind"] != "explain" {
		t.Fatalf("after a miss: %v", again)
	}
}

func (h *harness) retry(c *http.Cookie, it map[string]any, body map[string]any) resp {
	h.t.Helper()
	return h.do("POST", fmt.Sprintf("/api/review/questions/%v/retry", it["questionId"]), body, c)
}

func TestRetryOnceWithoutRescheduling(t *testing.T) {
	h, c, it := one(t)
	expect(t, h.retry(c, it, map[string]any{"answer": "right"}), 409, "answered") // not missed yet
	h.answer(c, it, "wrong", false)
	r := h.session(c, "").list("retry")
	if len(r) != 1 || r[0]["questionId"] != it["questionId"] || r[0]["question"] != it["question"] {
		t.Fatalf("to retry: %v", r)
	}
	// The AI being down leaves the retry open.
	h.ai.set(func(f *fakeAI) { f.err = errors.New("down") })
	expect(t, h.retry(c, it, map[string]any{"answer": "right they dance"}), 502, "review_failed")
	h.ai.set(func(f *fakeAI) { f.err = nil })

	got := h.retry(c, it, map[string]any{"answer": "right they dance"})
	expect(t, got, 200, "")
	if got.body["mark"] != "got_it" || got.body["feedback"] != "Because of the passage." {
		t.Fatalf("retried: %v", got.body)
	}
	if h.dueIn() != 1 || h.count(`SELECT count(*) FROM review_marks WHERE mark = 'missed'`) != 1 {
		t.Fatal("the retry changed the schedule or the first mark")
	}
	if n := len(h.session(c, "").list("retry")); n != 0 {
		t.Fatalf("%d still to retry", n)
	}
	expect(t, h.retry(c, it, map[string]any{"mark": "missed"}), 409, "answered")
}

func TestRetryIsForTodayOnly(t *testing.T) {
	h, c, it := one(t)
	h.mark(c, it, Missed)
	h.later(24 * time.Hour)
	if n := len(h.session(c, "").list("retry")); n != 0 {
		t.Fatalf("%d of yesterday's to retry", n)
	}
	expect(t, h.retry(c, it, map[string]any{"mark": "got_it"}), 409, "answered")
}

func TestOthersQuestionIs404(t *testing.T) {
	h, _, it := one(t)
	other := h.signIn("b@example.com")
	expect(t, h.answer(other, it, "right", false), 404, "not_found")
	expect(t, h.mark(other, it, GotIt), 404, "not_found")
	expect(t, h.retry(other, it, map[string]any{"mark": "got_it"}), 404, "not_found")
	expect(t, h.do("PATCH", fmt.Sprintf("/api/review/ideas/%v", it["ideaId"]), map[string]bool{"dropped": true}, other), 404, "not_found")
}

func TestDeletedHighlightIs404(t *testing.T) {
	h, c, it := one(t)
	if r := h.do("DELETE", "/api/highlights/1", nil, c); r.code != 204 {
		t.Fatal(r.code)
	}
	expect(t, h.answer(c, it, "right", false), 404, "not_found")
}

// The highlight goes while the AI is thinking: no mark, and no crash.
func TestDeletedWhileMarking(t *testing.T) {
	h, c, it := one(t)
	h.ai.set(func(f *fakeAI) {
		f.reply = func(decode.Question) string {
			h.db.Exec(`DELETE FROM highlights`)
			return `{"mark":"got_it","feedback":"Yes.","next_question":"And?"}`
		}
	})
	expect(t, h.answer(c, it, "right", false), 404, "not_found")
}

func TestDeleteAccountErasesReview(t *testing.T) {
	h, c, it := one(t)
	h.do("PUT", "/api/review/settings", map[string]string{"timeZone": "UTC"}, c)
	h.answer(c, it, "right", false)
	if r := h.do("POST", "/api/auth/delete-account", map[string]string{"email": "a@example.com"}, c); r.code >= 300 {
		t.Fatalf("delete: %d %v", r.code, r.body)
	}
	for _, table := range []string{"review_books", "review_ideas", "review_questions", "review_marks", "review_settings"} {
		if n := h.count(`SELECT count(*) FROM ` + table); n != 0 {
			t.Errorf("%s keeps %d rows", table, n)
		}
	}
}

func TestNoTextInLogs(t *testing.T) {
	h, c, it := one(t)
	h.ai.set(func(f *fakeAI) {
		f.reply = func(decode.Question) string { return `{"mark":"no","feedback":"SECRETFEEDBACK"` }
	})
	h.answer(c, it, "SECRETANSWER", false)
	for _, s := range []string{"SECRET", "Bees", "dance"} {
		if strings.Contains(h.logs.String(), s) {
			t.Fatalf("%q logged: %s", s, h.logs)
		}
	}
}

// On a later review, a changed mark starts from the card as it was before that review: not from
// a new card, and not from the one the wrong mark left.
func TestChangedMarkOnALaterReview(t *testing.T) {
	later := func(change bool) float64 {
		h, c, it := one(t)
		h.answer(c, it, "right they dance", false)
		h.later(30 * 24 * time.Hour)
		it = h.session(c, "").list("items")[0]
		if change {
			h.answer(c, it, "wrong", false)
			expect(t, h.mark(c, it, GotIt), 200, "")
		} else {
			h.answer(c, it, "right they dance", false)
		}
		return h.dueIn()
	}
	if got, want := later(true), later(false); got != want || want < 10 {
		t.Fatalf("due in %v days, want %v", got, want)
	}
}

// A fair answer to a loose question isn't Forgot. The AI judges that without the passage.
func TestFairAnswerIsNotMissed(t *testing.T) {
	for _, tc := range []struct {
		open, sensible, contradicts bool
		want                        string
	}{{true, true, false, "partly"}, {true, false, false, "missed"}, {false, true, false, "missed"}, {true, true, true, "missed"}} {
		h, c, it := one(t)
		h.ai.set(func(f *fakeAI) {
			f.reply = func(q decode.Question) string {
				if q.Name == "fair" {
					if strings.Contains(q.User, "directions") {
						t.Error("the passage was sent")
					}
					return toJSON(map[string]any{"answers": []string{}, "open": tc.open, "sensible": tc.sensible})
				}
				return toJSON(map[string]any{"contradicts": tc.contradicts, "mark": "missed", "feedback": "F", "next_question": "What does the passage say? This highlight?"})
			}
		})
		h.db.Exec(`UPDATE review_questions SET text = 'What do bees do?'`)
		r := h.do("POST", fmt.Sprintf("/api/review/questions/%v/answer", it["questionId"]), map[string]any{"answer": "x"}, c)
		expect(t, r, 200, "")
		if r.body["mark"] != tc.want {
			t.Errorf("%+v: %v", tc, r.body)
		}
		if n := h.count(`SELECT count(*) FROM review_questions WHERE text = 'What does the book say? The book?'`); n != 1 {
			t.Error("the next question speaks of a passage the reader can't see")
		}
	}
}
