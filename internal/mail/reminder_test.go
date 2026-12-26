package mail

import (
	"context"
	"net/mail"
	"strings"
	"testing"
)

func reminder(question string) ReminderData {
	return ReminderData{Title: "Deep Work", Authors: "Cal Newport", Question: question, More: 4, Hour: "8 am",
		URL: "https://penqalam.com/review?q=12", SettingsURL: "https://penqalam.com/settings?show=reminders", StopURL: "https://penqalam.com/unsubscribe?token=abc"}
}

func render(t *testing.T, d ReminderData) Rendered {
	t.Helper()
	r, err := loadTest(t).Render(ReviewReminder, d)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Read top to bottom: the book, the question, what to do, the button, the rest.
func TestReminderReadsInOrder(t *testing.T) {
	r := render(t, reminder("Why does shallow work crowd out deep work?"))
	if r.Subject != "A question from Deep Work" {
		t.Errorf("subject %q", r.Subject)
	}
	for part, body := range map[string]string{"text": r.Text, "html": r.HTML[strings.Index(r.HTML, "<h1"):]} {
		at := 0
		for _, want := range []string{"Why does shallow work", "Try to answer", "https://penqalam.com/review?q=12", "4 more are ready", "8 am", "/settings?show=reminders", "/unsubscribe?token=abc"} {
			i := strings.Index(body[at:], want)
			if i < 0 {
				t.Fatalf("%s: %q missing or out of order:\n%s", part, want, body)
			}
			at += i
		}
	}
	// The inbox shows the start of the body beside the subject: the question, not the wordmark.
	if q, logo := strings.Index(r.HTML, "Why does shallow"), strings.Index(r.HTML, ">Pen</span>"); q > logo {
		t.Error("no preview line")
	}
	if strings.Count(r.HTML, "<h1") != 1 || strings.Contains(r.HTML, "<img") {
		t.Error("want one heading and no images")
	}
	if strings.Contains(r.HTML, "because of an action on your") {
		t.Error("the footer gives the wrong reason")
	}
}

func TestReminderCounts(t *testing.T) {
	d := reminder("Why?")
	d.More = 1
	if r := render(t, d); !strings.Contains(r.Text, "1 more is ready") || !strings.Contains(r.HTML, "1 more is ready") {
		t.Error("one more")
	}
	d.More, d.Authors = 0, ""
	if r := render(t, d); strings.Contains(r.HTML, "more") && strings.Contains(r.HTML, "ready after") || strings.Contains(r.Text, "·") {
		t.Errorf("none more, no author:\n%s", r.Text)
	}
}

func TestReminderLongAndOddWords(t *testing.T) {
	long := render(t, reminder(strings.Repeat("Why is this so? ", 12)))
	short := render(t, reminder("Why?"))
	if !strings.Contains(short.HTML, "font-size:26px") || strings.Contains(long.HTML, "font-size:26px") || !strings.Contains(long.HTML, "font-size:21px") {
		t.Error("a long question should be set smaller")
	}
	d := reminder("Is 1 < 2 & \"so\"?\r\nBcc: x@example.com")
	d.Title = "Tom & <b>Jerry</b>\r\nBcc: y@example.com"
	r := render(t, d)
	if strings.ContainsAny(r.Subject, "\r\n") || !strings.HasPrefix(r.Subject, "A question from Tom & <b>Jerry</b>") {
		t.Errorf("subject %q", r.Subject)
	}
	if strings.Contains(r.HTML, "<b>Jerry") || !strings.Contains(r.HTML, "1 &lt; 2") {
		t.Error("not escaped")
	}
	if !strings.Contains(r.Text, `Is 1 < 2 & "so"?`) {
		t.Errorf("text escaped:\n%s", r.Text)
	}
}

func TestShortTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Deep Work":                            "Deep Work",
		"Deep Work: Rules for Focused Success": "Deep Work",
		": odd":                                ": odd",
		strings.Repeat("ab ", 40):              strings.TrimSpace(strings.Repeat("ab ", 19)) + "…",
		strings.Repeat("é", 80):                strings.Repeat("é", 59) + "…",
	} {
		if got := ShortTitle(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}

type caught struct{ raw []byte }

func (c *caught) Send(_ context.Context, _, _ string, raw []byte) error { c.raw = raw; return nil }

func TestExtraHeaders(t *testing.T) {
	from, _ := mail.ParseAddress("Penqalam <no-reply@penqalam.com>")
	c := &caught{}
	m := NewWith(from, loadTest(t), c)
	h := map[string]string{"List-Unsubscribe": "<https://penqalam.com/api/review/unsubscribe?token=abc>", "List-Unsubscribe-Post": "List-Unsubscribe=One-Click"}
	if err := m.SendWith(context.Background(), "reader@example.com", ReviewReminder, samples[ReviewReminder], h); err != nil {
		t.Fatal(err)
	}
	got, err := mail.ReadMessage(strings.NewReader(string(c.raw)))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range h {
		if got.Header.Get(k) != v {
			t.Errorf("%s = %q", k, got.Header.Get(k))
		}
	}
	c.raw = nil
	if err := m.SendWith(context.Background(), "reader@example.com", ReviewReminder, samples[ReviewReminder], map[string]string{"X": "a\r\nBcc: b"}); err == nil || c.raw != nil {
		t.Fatal("a header with a line break was sent")
	}
}

// Outlook for Windows ignores max-width and a link's padding.
func TestOutlook(t *testing.T) {
	html := render(t, reminder("Why?")).HTML
	open, end := strings.Index(html, `<!--[if mso]><table role="presentation" width="520"`), strings.LastIndex(html, "</table><![endif]-->")
	if open < 0 || end < open || !strings.Contains(html, "mso-padding-alt:12px 16px") {
		t.Errorf("no fixed column or button padding for Outlook:\n%s", html)
	}
}
