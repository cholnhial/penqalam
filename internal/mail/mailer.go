// Package mail renders Penqalam's emails from templates and sends them over SMTP.
package mail

import (
	"context"
	"fmt"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// Email names, one per pair of files in templates/.
const (
	VerifyEmail    = "verify_email"
	ResetPassword  = "reset_password"
	TestEmail      = "test"
	ReviewReminder = "review_reminder"
)

// LinkData is the data for VerifyEmail and ResetPassword.
type LinkData struct {
	URL       string // single-use link
	ExpiresIn string // e.g. "24 hours"
}

// TestData is the data for TestEmail (penqalam mail-test).
type TestData struct {
	Version string
	Host    string
}

// ReminderData is the data for ReviewReminder. It has no field for the passage or the answer:
// the point is to recall them.
type ReminderData struct {
	Title       string
	Authors     string // "" = unknown
	Question    string
	More        int    // questions ready after this one
	Hour        string // e.g. "8 am"
	URL         string // opens Review at the question
	SettingsURL string
	StopURL     string
}

// ShortTitle is the book's title as the subject and the email name it.
func (d ReminderData) ShortTitle() string { return ShortTitle(d.Title) }

// LongQuestion says the question needs smaller type to stay easy to take in.
func (d ReminderData) LongQuestion() bool { return utf8.RuneCountInString(d.Question) > 140 }

// ShortTitle is a book's title without its subtitle, at most 60 characters.
func ShortTitle(title string) string {
	title = strings.Join(strings.Fields(title), " ")
	if main, _, ok := strings.Cut(title, ": "); ok && main != "" {
		title = main
	}
	r := []rune(title)
	if len(r) <= 60 {
		return title
	}
	short := string(r[:59])
	if i := strings.LastIndexByte(short, ' '); i > 0 {
		short = short[:i]
	}
	return short + "…"
}

// Mailer renders and sends emails.
type Mailer struct {
	from      *mail.Address
	templates *Templates
	transport Transport
}

// New builds a Mailer from cfg. Without MAIL_HOST it logs emails to stderr instead of sending.
func New(cfg Config) (*Mailer, error) {
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("MAIL_FROM %q: %w", cfg.From, err)
	}
	t, err := LoadTemplates(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	var tr Transport = Log{W: os.Stderr}
	if cfg.Enabled() {
		tr = SMTP{Host: cfg.Host, Port: cfg.Port, Username: cfg.Username, Password: cfg.Password}
	}
	return &Mailer{from: from, templates: t, transport: tr}, nil
}

// NewWith is for tests: explicit templates and transport.
func NewWith(from *mail.Address, t *Templates, tr Transport) *Mailer {
	return &Mailer{from: from, templates: t, transport: tr}
}

// Send renders the named email with data and delivers it to one recipient.
func (m *Mailer) Send(ctx context.Context, to, name string, data any) error {
	return m.SendWith(ctx, to, name, data, nil)
}

// SendWith is Send with extra headers, such as List-Unsubscribe.
func (m *Mailer) SendWith(ctx context.Context, to, name string, data any, headers map[string]string) error {
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("recipient %q: %w", to, err)
	}
	r, err := m.templates.Render(name, data)
	if err != nil {
		return err
	}
	msg := &Message{From: m.from, To: rcpt, Subject: r.Subject, Text: r.Text, HTML: r.HTML, Headers: headers}
	raw, err := msg.Bytes(time.Now())
	if err != nil {
		return err
	}
	return m.transport.Send(ctx, m.from.Address, rcpt.Address, raw)
}

// Describe says where mail goes, for the startup log. It never includes the password.
func (m *Mailer) Describe() string {
	switch t := m.transport.(type) {
	case SMTP:
		return fmt.Sprintf("smtp %s:%d as %s, from %s", t.Host, t.Port, t.Username, m.from.Address)
	default:
		return "log only (MAIL_HOST not set)"
	}
}
