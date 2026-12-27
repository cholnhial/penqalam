package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/decode"
)

func TestSignedOut(t *testing.T) {
	h := newHarness(t)
	expect(t, h.do("GET", "/api/review", nil, nil), 401, "unauthenticated")
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{1}}, nil), 401, "unauthenticated")
}

func TestOnlyBooksInReviewAreSent(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	in := h.book(c, "Chosen", "Bees dance to share directions")
	h.book(c, "Private", "Nobody else should read this")
	r := h.do("GET", "/api/review", nil, c)
	if r.body["started"] != false || h.ai.count("ideas") != 0 {
		t.Fatalf("before starting: %v, %d asked", r.body, h.ai.count("ideas"))
	}
	h.review(c, in)
	r = h.do("GET", "/api/review", nil, c)
	if r.body["started"] != true || r.body["ready"] != float64(1) || r.body["preparing"] != false {
		t.Fatalf("started: %v", r.body)
	}
	for _, q := range h.ai.asked {
		if strings.Contains(q.User, "Nobody else") || strings.Contains(q.User, "Private") {
			t.Fatal("a book not in review was sent")
		}
	}
	// Another reader's book can't be reviewed.
	other := h.signIn("b@example.com")
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{in}}, other), 404, "not_found")
}

func TestSkippedIsNotAskedAgain(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "a fragment", "Bees dance to share directions")
	h.review(c, b)
	h.review(c, b)
	if n := h.ai.count("ideas"); n != 1 {
		t.Fatalf("asked %d times", n)
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'skipped'`); n != 1 {
		t.Fatalf("%d skipped", n)
	}
}

func passagesOf(t *testing.T, q decode.Question) []askPassage {
	t.Helper()
	var in ideasAsk
	if err := json.Unmarshal([]byte(q.User), &in); err != nil {
		t.Fatal(err)
	}
	return in.Passages
}

func TestBatchLimits(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	many := h.book(c, "Many")
	for i := range 23 {
		h.highlight(c, many, fmt.Sprintf("Idea number %d of many", i))
	}
	h.review(c, many)
	first := passagesOf(t, h.ai.asked[0])
	if len(first) != 20 || !strings.Contains(first[0].Text, "number 22 ") {
		t.Fatalf("%d in the first batch, newest %q", len(first), first[0].Text)
	}
	h.ai.set(func(f *fakeAI) { f.asked = nil })
	long := h.book(c, "Long")
	for range 6 {
		h.highlight(c, long, strings.Repeat("Long words go on. ", 500)) // 9,000 characters
	}
	h.review(c, long)
	got := passagesOf(t, h.ai.asked[0])
	if len(got) != 4 || len(got[0].Text) > 6100 {
		t.Fatalf("%d long passages, the first of %d characters", len(got), len(got[0].Text))
	}
}

func TestUnknownNumbersIgnored(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "Bees dance to share directions", "Drones do no work")
	h.ai.set(func(f *fakeAI) {
		f.reply = func(decode.Question) string {
			return `{"items":[{"n":99,"keep":true,"idea":"x","points":[],"words_to_hide":[],"question":"x?"},{"n":1,"keep":true,"idea":"Drones","points":[],"words_to_hide":[],"question":"What of drones?"}]}`
		}
	})
	h.review(c, b)
	if a, s := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'active'`), h.count(`SELECT count(*) FROM review_ideas WHERE status = 'skipped'`); a != 1 || s != 1 {
		t.Fatalf("%d active, %d skipped", a, s)
	}
}

func TestEmptyReplySkipsNothing(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "Bees dance to share directions")
	h.ai.set(func(f *fakeAI) { f.reply = func(decode.Question) string { return `{"items":[]}` } })
	h.review(c, b)
	if n := h.count(`SELECT count(*) FROM review_ideas`); n != 0 {
		t.Fatalf("%d ideas from an empty reply", n)
	}
}

func TestEditedHighlightKeepsItsSchedule(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees")
	id := h.highlight(c, b, "Bees dance to share directions")
	h.review(c, b)
	if _, err := h.db.Exec(`UPDATE review_ideas SET card = '{"Reps":3}', due_at = 12345`); err != nil {
		t.Fatal(err)
	}
	expect(t, h.do("PATCH", "/api/highlights/"+strconv.Itoa(id), map[string]string{"text": "Wasps do not dance"}, c), 200, "")
	h.review(c, b)
	var idea, card string
	var due int64
	h.db.QueryRow(`SELECT idea, card, due_at FROM review_ideas`).Scan(&idea, &card, &due)
	if !strings.Contains(idea, "Wasps") || card != `{"Reps":3}` || due != 12345 {
		t.Fatalf("idea %q, card %q, due %d", idea, card, due)
	}
	if n := h.count(`SELECT count(*) FROM review_questions WHERE text LIKE '%Wasps%'`); n != 1 {
		t.Fatalf("%d questions on the new text", n)
	}
}

func TestNewHighlightsPickedUp(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "Bees dance to share directions")
	h.review(c, b)
	h.highlight(c, b, "Drones do no work")
	h.do("GET", "/api/review", nil, c)
	h.svc.jobs.Wait()
	if r := h.do("GET", "/api/review", nil, c); r.body["ready"] != float64(2) {
		t.Fatalf("after a new highlight: %v", r.body)
	}
}

func TestAIFailureLeavesThemForLater(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "Bees dance to share directions")
	h.ai.set(func(f *fakeAI) { f.err = errors.New("down") })
	h.review(c, b)
	// A failure isn't tried again at every look, which would spend the day's calls.
	h.do("GET", "/api/review", nil, c)
	h.svc.jobs.Wait()
	if n := h.ai.count("ideas"); n != 1 {
		t.Fatalf("asked %d times while down", n)
	}
	h.ai.set(func(f *fakeAI) { f.err = nil })
	h.later(11 * time.Minute)
	h.do("GET", "/api/review", nil, c)
	h.svc.jobs.Wait()
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE status = 'active'`); n != 1 {
		t.Fatalf("%d ideas once back", n)
	}
}

func TestOneBatchAtATime(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "Bees dance to share directions")
	hold := make(chan struct{})
	h.ai.set(func(f *fakeAI) { f.hold = hold })
	expect(t, h.do("PUT", "/api/review/books", map[string]any{"bookIds": []int{b}}, c), 200, "")
	for range 3 {
		if r := h.do("GET", "/api/review", nil, c); r.body["preparing"] != true {
			t.Fatalf("while preparing: %v", r.body)
		}
	}
	close(hold)
	h.svc.jobs.Wait()
	if n := h.ai.count("ideas"); n != 1 {
		t.Fatalf("asked %d times", n)
	}
}

func TestHintHidesOnlyWordsInThePassage(t *testing.T) {
	const passage = "In short order we lose 70 percent of what we read"
	for _, c := range []struct {
		hide []string
		want string
	}{
		{[]string{"70 percent"}, "In short order we lose [ … ] of what we read"},
		{[]string{"80 percent", "short order"}, "In [ … ] we lose 70 percent of what we read"},
		{[]string{"80 percent"}, ""},
		{[]string{passage}, ""},
		{nil, ""},
	} {
		if got := hint(passage, cleanHide(passage, c.hide)); got != c.want {
			t.Errorf("%v: %q, want %q", c.hide, got, c.want)
		}
	}
	if n := len(cleanHide(passage, []string{"short", "order", "lose", "read"})); n != 3 {
		t.Errorf("%d phrases hidden", n)
	}
}

func TestTimeZoneSetting(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	if r := h.do("PUT", "/api/review/settings", map[string]string{"timeZone": "Australia/Sydney"}, c); r.code != 204 {
		t.Fatalf("%d %v", r.code, r.body)
	}
	expect(t, h.do("PUT", "/api/review/settings", map[string]string{"timeZone": "Mars/Olympus"}, c), 400, "bad_time_zone")
}

// A highlight goes to the AI with those around it: by location in a Kindle book, else as saved.
func TestSendsHighlightsNearby(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.book(c, "Bees", "One", "Two", "Three", "Four "+strings.Repeat("x", 700), "Five")
	h.book(c, "Ants", "Never sent")
	near := func() map[string]nearby {
		h.ai.mu.Lock()
		defer h.ai.mu.Unlock()
		out := map[string]nearby{}
		for _, q := range h.ai.asked {
			for _, p := range passagesOf(t, q) {
				out[strings.Fields(p.Text)[0]] = p.nearby
			}
		}
		return out
	}
	h.review(c, b)
	got := near()
	if g := got["One"]; len(g.Before) != 0 || len(g.After) != 2 || g.After[0] != "Two" || g.After[1] != "Three" {
		t.Errorf("first: %+v", g)
	}
	if g := got["Three"]; len(g.Before) != 2 || g.Before[0] != "One" || g.Before[1] != "Two" || len([]rune(g.After[0])) > nearbyText+1 || g.After[1] != "Five" {
		t.Errorf("middle: %+v", g)
	}
	if g := got["Five"]; len(g.Before) != 2 || len(g.After) != 0 {
		t.Errorf("last: %+v", g)
	}
	// As a Kindle book, read back to front.
	h.db.Exec(`UPDATE highlights SET location = 100 - id, text = text || '.'`)
	h.ai.set(func(f *fakeAI) { f.asked = nil })
	h.look()
	if g := near()["Three."]; len(g.Before) != 2 || g.Before[0] != "Five." || g.After[0] != "Two." {
		t.Errorf("by location: %+v", g)
	}
}
