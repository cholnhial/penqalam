package mail

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// Sample data for every template. A new template without an entry here fails the test,
// so each email is rendered at least once in CI.
var samples = map[string]any{
	VerifyEmail:    LinkData{URL: "https://penqalam.com/verify?token=abc&x=1", ExpiresIn: "24 hours"},
	ResetPassword:  LinkData{URL: "https://penqalam.com/reset?token=abc&x=1", ExpiresIn: "1 hour"},
	TestEmail:      TestData{Version: "abc1234", Host: "linode"},
	ReviewReminder: reminder("Why does shallow work crowd out deep work?"),
}

func loadTest(t *testing.T) *Templates {
	t.Helper()
	tpl, err := LoadTemplates("https://penqalam.com/")
	if err != nil {
		t.Fatal(err)
	}
	return tpl
}

func TestEveryTemplateRenders(t *testing.T) {
	tpl := loadTest(t)
	if len(tpl.Names()) != len(samples) {
		t.Fatalf("templates %v, samples for %d; add sample data for new templates", tpl.Names(), len(samples))
	}
	for _, name := range tpl.Names() {
		data, ok := samples[name]
		if !ok {
			t.Fatalf("no sample data for template %q", name)
		}
		r, err := tpl.Render(name, data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if r.Subject == "" || strings.Contains(r.Subject, "\n") {
			t.Errorf("%s: subject %q", name, r.Subject)
		}
		for part, body := range map[string]string{"text": r.Text, "html": r.HTML} {
			if strings.Contains(body, "<no value>") {
				t.Errorf("%s %s: missing value", name, part)
			}
			if !strings.Contains(body, "https://penqalam.com") {
				t.Errorf("%s %s: no site link", name, part)
			}
		}
		if !strings.HasPrefix(r.HTML, "<!doctype html>") || !strings.Contains(r.HTML, "memories in ink") {
			t.Errorf("%s: html not wrapped in layout", name)
		}
	}
}

func TestLinksAreEscapedInHTMLOnly(t *testing.T) {
	r, err := loadTest(t).Render(VerifyEmail, samples[VerifyEmail])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Text, "token=abc&x=1") {
		t.Errorf("text body should contain the raw link:\n%s", r.Text)
	}
	if !strings.Contains(r.HTML, `href="https://penqalam.com/verify?token=abc&amp;x=1"`) {
		t.Errorf("html body should contain the escaped link:\n%s", r.HTML)
	}
}

func TestUnknownTemplate(t *testing.T) {
	if _, err := loadTest(t).Render("nope", nil); err == nil {
		t.Fatal("want error")
	}
}

func TestMessageIsValidMultipart(t *testing.T) {
	r, err := loadTest(t).Render(VerifyEmail, samples[VerifyEmail])
	if err != nil {
		t.Fatal(err)
	}
	m := &Message{
		From:    &mail.Address{Name: "Penqalam", Address: "no-reply@penqalam.com"},
		To:      &mail.Address{Address: "reader@example.com"},
		Subject: "Confirm your email — Penqalam", // non-ASCII must be encoded
		Text:    r.Text,
		HTML:    r.HTML,
	}
	raw, err := m.Bytes(time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != m.Subject {
		t.Errorf("subject = %q, %v", subject, err)
	}
	// Mailjet rewrites links through its tracker and adds a pixel unless told not to.
	for _, h := range []string{"X-Mailjet-TrackOpen", "X-Mailjet-TrackClick"} {
		if got := parsed.Header.Get(h); got != "0" {
			t.Errorf("%s = %q, want 0 (no tracking)", h, got)
		}
	}
	if !strings.HasSuffix(parsed.Header.Get("Message-ID"), "@penqalam.com>") {
		t.Errorf("Message-ID = %q", parsed.Header.Get("Message-ID"))
	}
	mediaType, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("content type %q, %v", mediaType, err)
	}

	mr := multipart.NewReader(parsed.Body, params["boundary"])
	var types []string
	for {
		p, err := mr.NextPart() // decodes quoted-printable
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(p)
		types = append(types, p.Header.Get("Content-Type"))
		if !strings.Contains(string(body), "token=abc") {
			t.Errorf("%s part lost the link", p.Header.Get("Content-Type"))
		}
	}
	if len(types) != 2 || !strings.HasPrefix(types[0], "text/plain") || !strings.HasPrefix(types[1], "text/html") {
		t.Errorf("parts = %v", types)
	}
}

func TestConfigDefaults(t *testing.T) {
	for _, k := range []string{"MAIL_HOST", "MAIL_PORT", "MAIL_USERNAME", "MAIL_PASSWORD", "MAIL_FROM", "APP_BASE_URL"} {
		t.Setenv(k, "")
	}
	c, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 587 || c.Enabled() || c.From != "Penqalam <no-reply@penqalam.com>" || c.BaseURL != "https://penqalam.com" {
		t.Fatalf("defaults = %+v", c)
	}

	t.Setenv("MAIL_HOST", "in-v3.mailjet.com")
	t.Setenv("MAIL_PORT", "465")
	if c, _ = ConfigFromEnv(); !c.Enabled() || c.Port != 465 {
		t.Fatalf("config = %+v", c)
	}

	t.Setenv("MAIL_PORT", "smtp")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("want error for a bad MAIL_PORT")
	}
}

// The client must refuse to authenticate over a connection it can't encrypt.
func TestSMTPRequiresSTARTTLS(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		io.WriteString(conn, "220 fake ESMTP\r\n")
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"):
				io.WriteString(conn, "250-fake\r\n250 AUTH PLAIN\r\n") // no STARTTLS
			case strings.HasPrefix(line, "QUIT"):
				io.WriteString(conn, "221 bye\r\n")
				return
			default:
				io.WriteString(conn, "250 ok\r\n")
			}
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	s := SMTP{Host: "127.0.0.1", Port: port, Username: "u", Password: "p", Timeout: 5 * time.Second}
	err = s.Send(context.Background(), "no-reply@penqalam.com", "reader@example.com", []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("err = %v, want a STARTTLS error", err)
	}
}

func TestMailerLogsWhenNotConfigured(t *testing.T) {
	var buf strings.Builder
	from, _ := mail.ParseAddress("Penqalam <no-reply@penqalam.com>")
	m := NewWith(from, loadTest(t), Log{W: &buf})
	if err := m.Send(context.Background(), "reader@example.com", ResetPassword, samples[ResetPassword]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "to reader@example.com") || !strings.Contains(buf.String(), "Subject: Reset your Penqalam password") {
		t.Fatalf("log = %s", buf.String())
	}
	if err := m.Send(context.Background(), "not an address", TestEmail, samples[TestEmail]); err == nil {
		t.Fatal("want error for a bad recipient")
	}
}
