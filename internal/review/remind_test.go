package review

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cholnhial/penqalam/internal/mail"
)

type letter struct {
	to      string
	data    mail.ReminderData
	headers map[string]string
}

// postman keeps the reminders sent. A failing one counts the tries too.
type postman struct {
	sent  []letter
	tries int
	err   error
}

func (p *postman) SendWith(_ context.Context, to, name string, data any, headers map[string]string) error {
	p.tries++
	if p.err != nil {
		return p.err
	}
	if name != mail.ReviewReminder {
		return fmt.Errorf("sent %q", name)
	}
	p.sent = append(p.sent, letter{to, data.(mail.ReminderData), headers})
	return nil
}

func (p *postman) to() (out []string) {
	for _, l := range p.sent {
		out = append(out, strings.TrimSuffix(l.to, "@example.com"))
	}
	return out
}

func (h *harness) settings(c *http.Cookie, in map[string]any) {
	h.t.Helper()
	expect(h.t, h.do("PUT", "/api/review/settings", in, c), 204, "")
}

func (h *harness) reminders(c *http.Cookie) map[string]any {
	h.t.Helper()
	r := h.do("GET", "/api/review/settings", nil, c)
	expect(h.t, r, 200, "")
	return r.body
}

func (h *harness) round() { h.svc.remind(context.Background()) }

// reader signs someone up with ideas to review and the reminder at 8 am UTC. It's 9 am.
func (h *harness) reader(name string, ideas int) *http.Cookie {
	h.t.Helper()
	c := h.signIn(name + "@example.com")
	h.review(c, h.book(c, "Bees", passages(ideas, name)...))
	h.settings(c, map[string]any{"timeZone": "UTC", "emailOn": true, "hour": 8})
	return c
}

func TestReminderSettings(t *testing.T) {
	h, c, _ := one(t)
	is := func(when string, on bool, hour float64, paused, offer bool) {
		t.Helper()
		got := h.reminders(c)
		if got["emailOn"] != on || got["hour"] != hour || got["paused"] != paused || got["offer"] != offer || got["available"] != true {
			t.Fatalf("%s: %v", when, got)
		}
	}
	is("at first", false, 8, false, true)
	h.settings(c, map[string]any{"timeZone": "Australia/Sydney"}) // as the app has always sent it
	is("zone only", false, 8, false, true)
	h.settings(c, map[string]any{"emailOn": true, "hour": 19})
	is("on", true, 19, false, false)
	h.settings(c, map[string]any{"emailOn": false})
	is("off again: not offered twice", false, 19, false, false)
	for _, bad := range []map[string]any{{}, {"hour": 24}, {"hour": -1}, {"hour": 7, "timeZone": "Nowhere"}, {"emailOn": "yes"}} {
		if r := h.do("PUT", "/api/review/settings", bad, c); r.code != 400 {
			t.Errorf("%v: %d", bad, r.code)
		}
	}
	is("refused changes", false, 19, false, false)

	b := h.signIn("b@example.com")
	h.settings(b, map[string]any{"hideOffer": true})
	if got := h.reminders(b); got["offer"] != false || got["emailOn"] != false {
		t.Fatalf("no thanks: %v", got)
	}
	expect(t, h.do("GET", "/api/review/settings", nil, nil), 401, "unauthenticated")
}

func TestReminderSent(t *testing.T) {
	h := newHarness(t)
	c := h.reader("a", 3)
	h.round()
	if len(h.post.sent) != 1 {
		t.Fatalf("sent %v; logs %s", h.post.sent, h.logs)
	}
	l := h.post.sent[0]
	first := h.session(c, "").list("items")[0]
	if l.to != "a@example.com" || l.data.Question != first["question"] || l.data.More != 2 || l.data.Title != "Bees" || l.data.Authors != "A. Writer" || l.data.Hour != "8 am" {
		t.Fatalf("%+v, first question %v", l, first)
	}
	if l.data.URL != fmt.Sprintf("https://penqalam.com/review?q=%v", first["questionId"]) || l.data.SettingsURL != "https://penqalam.com/settings?show=reminders" {
		t.Fatalf("links: %+v", l.data)
	}
	stop, _ := url.Parse(l.data.StopURL)
	if stop.Path != "/unsubscribe" || l.headers["List-Unsubscribe"] != "<https://penqalam.com/api/review/unsubscribe?"+stop.RawQuery+">" || l.headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
		t.Fatalf("unsubscribe: %v, %v", stop, l.headers)
	}
	h.round() // a later look, or a restart
	h.later(time.Hour)
	h.round()
	if len(h.post.sent) != 1 {
		t.Fatal("sent twice in a day")
	}
	if strings.Contains(h.logs.String(), "example.com") || strings.Contains(h.logs.String(), l.data.Question) {
		t.Errorf("logs: %s", h.logs)
	}
}

func TestReminderNotSent(t *testing.T) {
	for name, setUp := range map[string]func(h *harness, c *http.Cookie){
		"off":         func(h *harness, c *http.Cookie) { h.settings(c, map[string]any{"emailOn": false}) },
		"unconfirmed": func(h *harness, c *http.Cookie) { h.db.Exec(`UPDATE users SET email_verified_at = NULL`) },
		"no book":     func(h *harness, c *http.Cookie) { h.review(c) },
		"reviewed today": func(h *harness, c *http.Cookie) {
			expect(h.t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
		},
		"too early": func(h *harness, c *http.Cookie) { h.settings(c, map[string]any{"hour": 10}) },
		"too late":  func(h *harness, c *http.Cookie) { h.settings(c, map[string]any{"hour": 6}) },
	} {
		h := newHarness(t)
		setUp(h, h.reader("a", 3))
		h.round()
		if h.post.tries != 0 {
			t.Errorf("%s: sent", name)
		}
	}
}

// The hour is the reader's own, through clock changes, and up to three hours late.
func TestReminderHour(t *testing.T) {
	for _, tc := range []struct {
		zone string
		hour int
		at   string // UTC
		want bool
	}{
		{"UTC", 8, "2027-01-04T07:59:00Z", false},
		{"UTC", 8, "2027-01-04T08:00:00Z", true},
		{"UTC", 8, "2027-01-04T10:59:00Z", true},
		{"UTC", 8, "2027-01-04T11:00:00Z", false},
		{"Australia/Sydney", 8, "2027-01-03T21:05:00Z", true},  // summer time, +11
		{"Australia/Sydney", 8, "2027-07-03T21:05:00Z", false}, // winter, +10
		{"Australia/Sydney", 8, "2027-07-03T22:05:00Z", true},
		{"Asia/Kolkata", 0, "2027-01-04T18:35:00Z", true},
		{"America/New_York", 2, "2027-03-14T07:30:00Z", true}, // 2 am doesn't exist this day
		{"UTC", 23, "2027-01-04T23:30:00Z", true},
		{"UTC", 23, "2027-01-05T00:30:00Z", false}, // the day is over
	} {
		at, err := time.Parse(time.RFC3339, tc.at)
		if err != nil {
			t.Fatal(err)
		}
		if got := !(reminded{zone: tc.zone, hour: tc.hour}).next(at).After(at); got != tc.want {
			t.Errorf("%s at %d: %s = %v", tc.zone, tc.hour, tc.at, got)
		}
	}
}

func TestReminderBacksOff(t *testing.T) {
	h := newHarness(t)
	c := h.reader("a", 3)
	run := func(n int) (sent []int) {
		for day := range n {
			before := len(h.post.sent)
			h.round()
			if len(h.post.sent) > before {
				sent = append(sent, day)
			}
			h.later(24 * time.Hour)
		}
		return sent
	}
	if got := run(60); !slices.Equal(got, []int{0, 1, 2, 9, 16, 23, 30}) {
		t.Fatalf("sent on days %v", got)
	}
	if got := h.reminders(c); got["paused"] != true || got["emailOn"] != true {
		t.Fatalf("paused: %v", got)
	}
	expect(t, h.mark(c, h.session(c, "").list("items")[0], GotIt), 200, "")
	if h.reminders(c)["paused"] != false {
		t.Fatal("a review should start it afresh")
	}
	if got := run(4); !slices.Equal(got, []int{1, 2, 3}) { // reviewed on day 0
		t.Fatalf("after a review: %v", got)
	}
	h.settings(c, map[string]any{"emailOn": true})
	if got := run(2); !slices.Equal(got, []int{0, 1}) {
		t.Fatalf("after turning it on again: %v", got)
	}
}

func TestReminderCap(t *testing.T) {
	h := newHarness(t)
	for _, name := range []string{"a", "b", "c"} {
		h.reader(name, 1)
	}
	h.svc.reminders.PerDay = 2
	h.round()
	h.round()
	if got := h.post.to(); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("first day: %v", got)
	}
	if n := strings.Count(h.logs.String(), "REVIEW_EMAILS_PER_DAY"); n != 1 {
		t.Errorf("the cap was logged %d times: %s", n, h.logs)
	}
	h.later(24 * time.Hour)
	h.round()
	if got := h.post.to()[2:]; !slices.Equal(got, []string{"c", "a"}) { // c has waited longest
		t.Fatalf("second day: %v", got)
	}

	h.later(24 * time.Hour)
	h.svc.reminders.PerDay = 0
	h.round()
	if len(h.post.sent) != 4 {
		t.Fatal("0 should send none")
	}
	if got := h.reminders(h.signIn("d@example.com")); got["available"] != false || got["offer"] != false {
		t.Fatalf("offered while off: %v", got)
	}
}

func TestReminderFails(t *testing.T) {
	h := newHarness(t)
	for _, name := range []string{"a", "b", "c", "d"} {
		h.reader(name, 1)
	}
	h.post.err = errors.New("550 <A@Example.com>: no such user")
	h.round()
	if h.post.tries != 3 {
		t.Fatalf("%d tries; three failures should end the round", h.post.tries)
	}
	if strings.Contains(strings.ToLower(h.logs.String()), "example.com") || !strings.Contains(h.logs.String(), "550") {
		t.Errorf("logs: %s", h.logs)
	}
	if n := h.count(`SELECT sum(ignored) FROM review_settings`); n != 0 {
		t.Fatalf("unsent emails counted as ignored: %d", n)
	}
	h.post.err = nil
	h.round()
	if got := h.post.to(); !slices.Equal(got, []string{"d"}) {
		t.Fatalf("same day: %v", got)
	}
	h.later(24 * time.Hour)
	h.round()
	if len(h.post.sent) != 5 {
		t.Fatalf("next day: %v", h.post.to())
	}
}

func (h *harness) unsubscribe(method, query string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/review/unsubscribe?"+query, strings.NewReader("List-Unsubscribe=One-Click"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://mail.example.com")
	rec := httptest.NewRecorder()
	h.h.ServeHTTP(rec, req)
	return rec
}

func TestUnsubscribe(t *testing.T) {
	h := newHarness(t)
	c, b := h.reader("a", 1), h.reader("b", 1)
	h.round()
	link, _ := url.Parse(h.post.sent[0].data.StopURL)

	// Mail scanners open links by themselves: opening one changes nothing.
	if rec := h.unsubscribe("GET", link.RawQuery); rec.Code != 303 || rec.Header().Get("Location") != "/unsubscribe?"+link.RawQuery {
		t.Fatalf("GET: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, bad := range []string{"", "token=", "token=abc", link.RawQuery[:len(link.RawQuery)-4] + "AAAA", "token=%00"} {
		if rec := h.unsubscribe("POST", bad); rec.Code != 400 {
			t.Errorf("%q: %d", bad, rec.Code)
		}
	}
	if h.reminders(c)["emailOn"] != true {
		t.Fatal("turned off too soon")
	}
	for range 2 {
		if rec := h.unsubscribe("POST", link.RawQuery); rec.Code != 204 {
			t.Fatalf("POST: %d %s", rec.Code, rec.Body)
		}
	}
	if h.reminders(c)["emailOn"] != false || h.reminders(b)["emailOn"] != true {
		t.Fatal("it should turn off a's reminders only")
	}

	// A deleted account's link still answers, and never touches whoever has its number next.
	h.settings(c, map[string]any{"emailOn": true})
	h.db.Exec(`UPDATE users SET created_at = created_at + 1 WHERE email = 'a@example.com'`)
	if rec := h.unsubscribe("POST", link.RawQuery); rec.Code != 204 || h.reminders(c)["emailOn"] != true {
		t.Fatalf("an old account's link: %d %v", rec.Code, h.reminders(c))
	}
}

func TestHourName(t *testing.T) {
	for h, want := range map[int]string{0: "midnight", 1: "1 am", 11: "11 am", 12: "noon", 13: "1 pm", 23: "11 pm"} {
		if got := hourName(h); got != want {
			t.Errorf("%d: %q", h, got)
		}
	}
}

func TestReminderKeepsThePassage(t *testing.T) {
	h := newHarness(t)
	c := h.signIn("a@example.com")
	h.review(c, h.book(c, "Bees", "Bees dance to share directions with the hive, and the angle to the sun is the answer"))
	h.settings(c, map[string]any{"timeZone": "UTC", "emailOn": true, "hour": 8})
	h.round()
	if len(h.post.sent) != 1 || strings.Contains(fmt.Sprintf("%+v", h.post.sent), "the angle to the sun") {
		t.Fatalf("sent: %+v", h.post.sent)
	}
}

func TestPerDay(t *testing.T) {
	for in, want := range map[string]int{"": 100, "0": 0, "2000": 2000, " 50 ": 50, "-1": 100, "lots": 100} {
		if got := PerDay(in); got != want {
			t.Errorf("%q: %d", in, got)
		}
	}
}

// While the mail server can't be reached nothing is used up, and the next round tries again.
func TestReminderUnavailable(t *testing.T) {
	for name, ignored := range map[string]int{"daily": 0, "weekly": 4} {
		h := newHarness(t)
		h.reader("a", 1)
		h.reader("b", 1)
		before := h.svc.now().Add(-8 * 24 * time.Hour).Unix()
		h.db.Exec(`UPDATE review_settings SET ignored = ?, emailed_at = ?`, ignored, before)
		h.post.err = fmt.Errorf("%w: dial", mail.ErrUnavailable)
		h.round()
		if h.post.tries != 1 {
			t.Errorf("%s: %d tries in the round", name, h.post.tries)
		}
		if n := h.count(`SELECT count(*) FROM review_settings WHERE ignored = ? AND emailed_at = ?`, ignored, before); n != 2 {
			t.Errorf("%s: %d of 2 readers as before", name, n)
		}
		if n := h.count(`SELECT COALESCE(sum(sent), 0) FROM review_emails`); n != 0 {
			t.Errorf("%s: %d counted for the day", name, n)
		}
		h.post.err = nil
		h.later(15 * time.Minute)
		h.round()
		if got := h.post.to(); !slices.Equal(got, []string{"a", "b"}) {
			t.Errorf("%s: next round sent %v", name, got)
		}
	}
}

// Where clocks go forward at midnight, the day starts at 1 am.
func TestReminderDayStartsLate(t *testing.T) {
	for zone, day := range map[string]string{"Africa/Cairo": "2027-05-01", "Asia/Beirut": "2027-03-29", "UTC": "2027-05-01"} {
		at, err := time.ParseInLocation("2006-01-02 15:04", day+" 08:05", location(zone))
		if err != nil {
			t.Fatal(err)
		}
		r := reminded{zone: zone, hour: 8, emailedAt: at.AddDate(0, 0, -1).Unix()}
		if !r.dueOn(at) {
			t.Errorf("%s: not due the day after", zone)
		}
		r.emailedAt = at.Add(-time.Minute).Unix()
		if r.dueOn(at) {
			t.Errorf("%s: due twice in a day", zone)
		}
		r.ignored, r.emailedAt = 3, at.AddDate(0, 0, -6).Unix()
		if r.dueOn(at) || !r.dueOn(at.AddDate(0, 0, 1)) {
			t.Errorf("%s: weekly should be 7 days", zone)
		}
	}
}

func TestReminderChecksOnTheQuarterHour(t *testing.T) {
	for in, want := range map[string]string{"12:13:26": "12:15:01", "12:15:01": "12:30:01", "11:59:59": "12:00:01", "23:50:00": "00:00:01"} {
		at, _ := time.Parse(time.TimeOnly, in)
		if got := at.Add(untilCheck(at, 15*time.Minute)).Format(time.TimeOnly); got != want {
			t.Errorf("after %s: %s, want %s", in, got, want)
		}
	}
}

// Someone who hasn't opened Penqalam for a while still has a question at their hour.
func TestReminderPreparesFirst(t *testing.T) {
	start := func(change map[string]any) (*harness, *http.Cookie) {
		h := newHarness(t) // 9 am
		c := h.reader("a", 1)
		h.db.Exec(`DELETE FROM review_ideas`)
		h.ai.set(func(f *fakeAI) { f.asked = nil })
		h.settings(c, change)
		return h, c
	}
	round := func(h *harness) { h.round(); h.svc.jobs.Wait() }

	h, _ := start(map[string]any{"hour": 10})
	h.later(44 * time.Minute)
	round(h)
	if h.ai.count("ideas") != 0 {
		t.Fatal("prepared too early")
	}
	h.later(time.Minute) // 9:45
	round(h)
	if h.ai.count("ideas") != 1 || len(h.post.sent) != 0 {
		t.Fatalf("15 minutes before: %d calls, %d sent", h.ai.count("ideas"), len(h.post.sent))
	}
	h.later(15 * time.Minute)
	round(h)
	if len(h.post.sent) != 1 || h.ai.count("ideas") != 1 {
		t.Fatalf("on the hour: %d sent, %d calls", len(h.post.sent), h.ai.count("ideas"))
	}

	h, _ = start(map[string]any{"hour": 8}) // its hour has come with nothing ready
	round(h)
	h.later(15 * time.Minute)
	round(h)
	if len(h.post.sent) != 1 {
		t.Fatal("not sent at the next check")
	}

	for name, setUp := range map[string]func(h *harness, c *http.Cookie){
		"off":    func(h *harness, c *http.Cookie) { h.settings(c, map[string]any{"emailOn": false}) },
		"paused": func(h *harness, c *http.Cookie) { h.db.Exec(`UPDATE review_settings SET ignored = 7`) },
		"not their week": func(h *harness, c *http.Cookie) {
			h.db.Exec(`UPDATE review_settings SET ignored = 4, emailed_at = ?`, h.svc.now().Unix()-86400)
		},
		"already reviewed": func(h *harness, c *http.Cookie) {
			h.db.Exec(`UPDATE review_settings SET ignored = 0`)
			h.look()
			h.mark(c, h.session(c, "").list("items")[0], GotIt)
			h.highlight(c, 1, "Something new to prepare")
			h.ai.set(func(f *fakeAI) { f.asked = nil })
		},
	} {
		h, c := start(map[string]any{"hour": 10})
		setUp(h, c)
		h.later(45 * time.Minute)
		round(h)
		if n := h.ai.count("ideas"); n != 0 {
			t.Errorf("%s: %d calls", name, n)
		}
	}
}

// More readers than emails: whoever has waited longest goes, whatever their hour.
func TestReminderFairTurns(t *testing.T) {
	h := newHarness(t)
	h.later(-9 * time.Hour) // midnight
	cookies := map[string]*http.Cookie{}
	for i, name := range []string{"a", "b", "c", "d"} {
		cookies[name] = h.reader(name, 1)
		h.settings(cookies[name], map[string]any{"hour": 2 + 4*i})
	}
	h.db.Exec(`UPDATE review_settings SET ignored = -100`) // no backing off here
	// Someone with nothing to ask about never holds a place.
	h.settings(h.signIn("z@example.com"), map[string]any{"timeZone": "UTC", "emailOn": true, "hour": 3})
	h.svc.reminders.PerDay = 2
	day := func() []string {
		before := len(h.post.sent)
		for range 24 {
			h.round()
			h.later(time.Hour)
		}
		return h.post.to()[before:]
	}
	got := map[string]int{}
	for range 5 {
		sent := day()
		if len(sent) != 2 {
			t.Fatalf("%v sent in a day of 2", sent)
		}
		for _, name := range sent {
			got[name]++
		}
	}
	if len(got) != 4 || got["a"] != 3 || got["b"] != 3 || got["c"] != 2 || got["d"] != 2 {
		t.Fatalf("over five days: %v", got)
	}
	// Whoever has reviewed today gives up their place.
	expect(t, h.mark(cookies["c"], h.session(cookies["c"], "").list("items")[0], GotIt), 200, "")
	if sent := day(); !slices.Equal(sent, []string{"a", "d"}) {
		t.Fatalf("c has reviewed: %v", sent)
	}
	if n := strings.Count(h.logs.String(), "REVIEW_EMAILS_PER_DAY"); n != 6 {
		t.Errorf("logged %d times in six days", n)
	}
}

// A place can be for tomorrow where the reader lives.
func TestReminderFairAcrossZones(t *testing.T) {
	h := newHarness(t) // 9 am, 8 pm in Sydney
	a := h.reader("a", 6)
	h.reader("b", 1)
	h.settings(a, map[string]any{"timeZone": "Australia/Sydney"})
	h.db.Exec(`UPDATE review_settings SET emailed_at = 1 WHERE user_id = 2`)
	h.svc.reminders.PerDay = 1
	h.round()
	if len(h.post.sent) != 0 {
		t.Fatalf("a has waited longer, but %v was sent", h.post.to())
	}
	h.later(12 * time.Hour)
	h.round()
	if got := h.post.to(); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("sent %v", got)
	}
}

// Someone who reviews every evening before their hour never needs a reminder, and mustn't keep
// a place from someone whose hour is over by then.
func TestReminderPlaceNotHeldByEarlyReviewers(t *testing.T) {
	h := newHarness(t)
	h.later(-9 * time.Hour) // midnight
	a := h.reader("a", 30)
	h.reader("b", 1)
	h.settings(a, map[string]any{"hour": 20})
	h.db.Exec(`UPDATE review_settings SET ignored = -100`)
	h.svc.reminders.PerDay = 1
	for range 7 {
		for hour := range 24 {
			if hour == 18 {
				if items := h.session(a, "").list("items"); len(items) > 0 {
					h.mark(a, items[0], GotIt)
				}
			}
			h.round()
			h.later(time.Hour)
		}
	}
	if got := h.post.to(); len(got) < 6 || slices.Contains(got, "a") {
		t.Fatalf("in seven days: %v; b should have nearly all", got)
	}
}

// No place is held for tomorrow by someone with nothing to ask then.
func TestReminderPlaceNeedsAQuestionTomorrow(t *testing.T) {
	h := newHarness(t) // 9 am, 8 pm in Sydney
	a := h.reader("a", 1)
	h.reader("b", 1)
	h.settings(a, map[string]any{"timeZone": "Australia/Sydney"})
	expect(t, h.mark(a, h.session(a, "").list("items")[0], GotIt), 200, "") // back in 3 days
	h.svc.reminders.PerDay = 1
	h.round()
	if got := h.post.to(); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("sent %v", got)
	}
}

// The loop itself keeps to the clock: started just before 8, it sends at 8 and not 15 minutes on.
func TestReminderLoopFollowsTheClock(t *testing.T) {
	h := newHarness(t)
	h.reader("a", 1)
	h.later(-time.Hour - time.Millisecond) // 7:59:59.999
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.svc.RunReminders(ctx, 15*time.Minute); close(done) }()
	defer func() { stop(); <-done }()
	time.Sleep(300 * time.Millisecond) // the round at the start has been, and found nobody
	h.later(2 * time.Second)
	for range 40 {
		if h.count(`SELECT COALESCE(sum(sent), 0) FROM review_emails`) == 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("nothing sent just after the hour")
}
