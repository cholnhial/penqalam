package review

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

func (h *harness) bookSession(c *http.Cookie, book int) []map[string]any {
	h.t.Helper()
	r := h.do("GET", fmt.Sprintf("/api/review/books/%d/session", book), nil, c)
	expect(h.t, r, 200, "")
	return r.list("items")
}

func (h *harness) practise(c *http.Cookie, it map[string]any, body map[string]any) resp {
	h.t.Helper()
	return h.do("POST", fmt.Sprintf("/api/review/questions/%v/practice", it["questionId"]), body, c)
}

func (h *harness) say(c *http.Cookie, it map[string]any, m Mark) {
	h.t.Helper()
	expect(h.t, h.practise(c, it, map[string]any{"mark": m}), 200, "")
}

func practiceOnly(items []map[string]any) (out []map[string]any) {
	for _, it := range items {
		if it["counts"] != true {
			out = append(out, it)
		}
	}
	return out
}

func (h *harness) card(idea any) (card fsrs.Card, due time.Time) {
	h.t.Helper()
	var raw string
	var at int64
	if err := h.db.QueryRow(`SELECT card, due_at FROM review_ideas WHERE id = ?`, idea).Scan(&raw, &at); err != nil {
		h.t.Fatal(err)
	}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &card); err != nil {
			h.t.Fatal(err)
		}
	}
	return card, time.Unix(at, 0).UTC()
}

// known is a reader with a book of n ideas reviewed 5 days ago and next due in 9.
func known(t *testing.T, n int) (*harness, *http.Cookie, int) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.shelved(c, "Bees", n, 1, false)
	h.review(c, b)
	for h.count(`SELECT count(*) FROM review_ideas`) < n {
		h.db.Exec(`UPDATE review_ideas SET card = '{}'`) // asked, so more are prepared
		h.look()
	}
	at := h.svc.now().AddDate(0, 0, -5)
	card := mustNext(t, mustNext(t, fsrs.NewCard(at.AddDate(0, 0, -3)), GotIt, at.AddDate(0, 0, -3)), GotIt, at)
	h.db.Exec(`UPDATE review_ideas SET card = ?, due_at = ?`, toJSON(card), card.Due.Unix())
	return h, c, b
}

func TestPracticeOrderAndWhatCounts(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.shelved(c, "Bees", 9, 1, false)
	h.review(c, b)
	ids := h.ideas()
	h.seen(ids[0], 30) // due
	h.seen(ids[1], 1)  // not due
	h.seen(ids[2], 2)  // nor this, but more faded
	h.db.Exec(`UPDATE review_ideas SET status = 'dropped' WHERE id = ?`, ids[3])
	items := h.bookSession(c, b)
	var counts []any
	for _, it := range items {
		counts = append(counts, it["counts"])
	}
	if want := []any{true, true, true, true, false, false, false, false}; !slices.Equal(counts, want) {
		t.Fatalf("one due and today's three new count, two seen and two new don't, one is stopped: %v", counts)
	}
	idea := func(i int) int64 { return int64(items[i]["ideaId"].(float64)) }
	if idea(0) != ids[0] || idea(4) != ids[2] || idea(5) != ids[1] {
		t.Fatalf("order: %v %v %v of %v", idea(0), idea(4), idea(5), ids)
	}
	if items[0]["returns"] != false || items[4]["returns"] != true || items[7]["returns"] != false {
		t.Fatalf("only an idea seen before and not due returns when forgotten: %v", items)
	}
	h.say(c, items[4], GotIt)
	if again := h.bookSession(c, b); again[len(again)-1]["ideaId"] != items[4]["ideaId"] {
		t.Fatal("what was practised today should come last")
	}
}

func TestPracticeLeavesTheScheduleAlone(t *testing.T) {
	h, c, b := known(t, 6)
	before := h.count(`SELECT sum(due_at) FROM review_ideas`)
	for i, it := range h.bookSession(c, b) {
		if it["counts"] != false {
			t.Fatalf("not due: %v", it)
		}
		r := h.practise(c, it, map[string]any{"answer": []string{"right", "half", "wrong"}[i%3]})
		expect(t, r, 200, "")
		if want := []any{"got_it", "partly", "missed"}[i%3]; r.body["mark"] != want || r.body["feedback"] == "" {
			t.Fatalf("%v, want %v", r.body, want)
		}
		if i%3 < 2 {
			h.say(c, it, []Mark{GotIt, Partly}[i%3])
		}
	}
	if h.count(`SELECT sum(due_at) FROM review_ideas`) != before || h.count(`SELECT count(*) FROM review_marks`) != 0 {
		t.Fatal("only a final Forgot may change anything")
	}
	if s := h.session(c, ""); s.body["doneToday"] != 0.0 {
		t.Fatalf("counted for the day: %v", s.body)
	}
}

func TestForgottenInPracticeComesTomorrow(t *testing.T) {
	h, c, b := known(t, 8)
	it := h.bookSession(c, b)[7]
	h.say(c, it, Missed)
	card, due := h.card(it["ideaId"])
	if want := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC); !due.Equal(want) || card.ScheduledDays > 5 || card.Lapses != 1 {
		t.Fatalf("due %v, card %+v", due, card)
	}
	h.later(time.Minute)
	h.say(c, it, Missed)
	if again, _ := h.card(it["ideaId"]); again.Lapses != 1 || again.Stability != card.Stability {
		t.Fatalf("missed twice: %+v", again)
	}
	if n := len(h.session(c, "").list("items")); n != 0 {
		t.Fatalf("%d asked today", n)
	}
	for _, id := range h.ideas() { // everything else is due too, and long faded
		if float64(id) != it["ideaId"] {
			h.seen(id, 60)
		}
	}
	h.later(24 * time.Hour)
	if got := h.session(c, "").list("items"); len(got) != 5 || got[0]["ideaId"] != it["ideaId"] {
		t.Fatalf("tomorrow it's first: %v", got)
	}
}

func TestPracticeAfterTodaysReview(t *testing.T) {
	h, c, b := known(t, 1)
	h.db.Exec(`UPDATE review_ideas SET due_at = 1`)
	expect(t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
	it := h.bookSession(c, b)[0]
	before, _ := h.card(it["ideaId"])
	h.say(c, it, Missed)
	if after, _ := h.card(it["ideaId"]); after.Stability != before.Stability {
		t.Fatal("an idea reviewed today keeps today's mark")
	}
}

func TestNewIdeasStayNew(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	b := h.shelved(c, "Bees", 8, 1, false)
	h.review(c, b)
	for _, it := range practiceOnly(h.bookSession(c, b)) {
		h.say(c, it, Missed)
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE card = '' AND due_at = 0`); n != 8 {
		t.Fatalf("%d of 8 still new", n)
	}
	h.markAll(c, GotIt)
	h.db.Exec(`DELETE FROM review_marks`) // room for new ones again today
	if n := len(h.session(c, "").list("items")); n != 0 {
		t.Fatalf("%d practised today are asked again today", n)
	}
	h.later(24 * time.Hour)
	if n := len(h.session(c, "").list("items")); n != 3 {
		t.Fatalf("%d new tomorrow, want 3", n)
	}
}

func TestPracticeMarkingLimit(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	for range practiceAI {
		expect(t, h.practise(c, it, map[string]any{"answer": "right"}), 200, "")
	}
	expect(t, h.practise(c, it, map[string]any{"answer": "right"}), 409, "review_limit")
	h.say(c, it, GotIt) // by themselves
	h.db.Exec(`UPDATE review_ideas SET due_at = 1`)
	q := h.session(c, "").list("items")[0]
	expect(t, h.do("POST", fmt.Sprintf("/api/review/questions/%v/answer", q["questionId"]), map[string]any{"answer": "right"}, c), 200, "")
	h.later(24 * time.Hour)
	expect(t, h.practise(c, it, map[string]any{"answer": "right"}), 200, "")
}

func TestPracticeRefused(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	other := h.signIn("b@example.com")
	path := fmt.Sprintf("/api/review/books/%d/session", b)
	expect(t, h.do("GET", path, nil, other), 404, "not_found")
	expect(t, h.do("GET", path, nil, nil), 401, "unauthenticated")
	expect(t, h.practise(other, it, map[string]any{"mark": Missed}), 404, "not_found")
	expect(t, h.practise(c, it, map[string]any{}), 400, "invalid")
	expect(t, h.practise(c, it, map[string]any{"mark": "superb"}), 400, "invalid")
	h.review(c)
	expect(t, h.do("GET", path, nil, c), 404, "not_found")
	expect(t, h.practise(c, it, map[string]any{"answer": "right"}), 404, "not_found")
	expect(t, h.practise(c, it, map[string]any{"mark": Missed}), 404, "not_found")
}

func TestPracticeRestartsReminders(t *testing.T) {
	h, c, b := known(t, 1)
	h.settings(c, map[string]any{"timeZone": "UTC", "emailOn": true, "hour": 8})
	h.db.Exec(`UPDATE review_settings SET ignored = 7`)
	h.say(c, h.bookSession(c, b)[0], GotIt)
	if h.reminders(c)["paused"] != false {
		t.Fatal("still paused")
	}
}

// A review soon after practice says little about the reader's own memory.
func TestTuningSkipsPractised(t *testing.T) {
	h, c, b := known(t, 2)
	it := h.bookSession(c, b)[0]
	h.say(c, it, GotIt)
	h.later(9 * 24 * time.Hour)
	for _, it := range h.session(c, "").list("items") {
		expect(t, h.mark(c, it, GotIt), 200, "")
	}
	tx, err := h.db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if past, err := repeatsOf(t.Context(), tx, 1); err != nil || len(past) != 1 {
		t.Fatalf("%d reviews counted (%v), want the one not practised", len(past), err)
	}
}

// The daily review goes on exactly the same beside a reader's weekly practice of a whole book.
func TestPracticeDoesNotDisturbTheDays(t *testing.T) {
	run := func(practising bool) (days []string) {
		h := newHarness(t)
		c := h.signIn("a@example.com")
		now := h.shelved(c, "Now", 20, 0, false)
		h.review(c, now, h.shelved(c, "X", 30, 30, true), h.shelved(c, "Y", 30, 40, true))
		for day := range 30 {
			items := h.session(c, "").list("items")
			asked := ""
			for i, it := range items {
				m := GotIt
				if (day+i)%8 == 0 {
					m = Missed
				}
				expect(t, h.mark(c, it, m), 200, "")
				asked += fmt.Sprint(it["ideaId"], " ")
			}
			days = append(days, fmt.Sprint(asked, h.count(`SELECT sum(due_at) FROM review_ideas`)))
			if practising && day%7 == 0 {
				for _, it := range practiceOnly(h.bookSession(c, now)) {
					h.say(c, it, GotIt)
				}
			}
			h.later(24 * time.Hour)
		}
		return days
	}
	without, with := run(false), run(true)
	for i := range without {
		if without[i] != with[i] {
			t.Fatalf("day %d: %s without practice, %s with", i, without[i], with[i])
		}
	}
}

func TestForgettingMuchInPracticeClears(t *testing.T) {
	h, c, b := known(t, 20)
	for _, it := range h.bookSession(c, b) {
		h.say(c, it, Missed)
	}
	for day := 1; day <= 40; day++ {
		h.later(24 * time.Hour)
		if n := len(h.markAll(c, GotIt)); n > 5 {
			t.Fatalf("day %d: %d questions", day, n)
		}
	}
	if n := h.count(`SELECT count(*) FROM review_ideas WHERE due_at < ?`, h.svc.now().AddDate(0, 0, -2).Unix()); n != 0 {
		t.Fatalf("%d still late after 40 days", n)
	}
}

// Answers sent at the same moment can't get past the day's marking.
func TestPracticeLimitHoldsAtOnce(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	hold := make(chan struct{})
	h.ai.set(func(f *fakeAI) { f.asked, f.hold = nil, hold })
	codes := make(chan int, practiceAI+5)
	for range practiceAI + 5 {
		go func() { codes <- h.practise(c, it, map[string]any{"answer": "right"}).code }()
	}
	for range 5 { // refused while the others are still being marked
		select {
		case code := <-codes:
			if code != 409 {
				t.Errorf("got %d, want 409", code)
			}
		case <-time.After(3 * time.Second):
			close(hold)
			t.Fatal("more answers than the limit are being marked")
		}
	}
	close(hold)
	for range practiceAI {
		<-codes
	}
	if n := h.ai.count("mark"); n != practiceAI {
		t.Fatalf("%d AI calls, want %d", n, practiceAI)
	}
}

// An answer the AI couldn't mark doesn't use one up.
func TestPracticeLimitCountsMarkedOnly(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	h.ai.set(func(f *fakeAI) { f.err = fmt.Errorf("down") })
	for range practiceAI + 1 {
		expect(t, h.practise(c, it, map[string]any{"answer": "right"}), 502, "review_failed")
	}
}

// Tomorrow is the reader's own, and a page left open overnight can't undo or double anything.
func TestPracticeTomorrowIsTheReaders(t *testing.T) {
	h, c, b := known(t, 2) // 9 am, 8 pm in Sydney
	h.settings(c, map[string]any{"timeZone": "Australia/Sydney"})
	items := h.bookSession(c, b)
	h.say(c, items[0], Missed)
	if _, due := h.card(items[0]["ideaId"]); !due.Equal(time.Date(2027, 1, 4, 13, 0, 0, 0, time.UTC)) {
		t.Fatalf("due %v, want midnight in Sydney", due)
	}
	h.later(5 * time.Hour) // 1 am there
	got := h.session(c, "").list("items")
	if len(got) != 1 || got[0]["ideaId"] != items[0]["ideaId"] {
		t.Fatalf("asked %v", got)
	}
	expect(t, h.mark(c, got[0], GotIt), 200, "")
	before, _ := h.card(items[0]["ideaId"])
	h.say(c, items[0], Missed) // from yesterday's page
	if after, _ := h.card(items[0]["ideaId"]); after.Stability != before.Stability {
		t.Fatal("yesterday's page changed today's review")
	}
}

// A missed answer can take a second call, and that counts too.
func TestPracticeLimitCountsCalls(t *testing.T) {
	h, c, b := known(t, 1)
	it := h.bookSession(c, b)[0]
	h.ai.set(func(f *fakeAI) { f.asked = nil })
	for range practiceAI {
		h.practise(c, it, map[string]any{"answer": "wrong"})
	}
	if n := h.ai.count("mark") + h.ai.count("fair"); n > practiceAI+1 {
		t.Fatalf("%d AI calls", n)
	}
}
