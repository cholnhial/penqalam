// Package mail renders Penqalam's emails from templates and sends them over SMTP.
package mail

import (
	"context"
	"fmt"
	"net/mail"
	"os"
	"time"
)

// Email names, one per pair of files in templates/.
const (
	VerifyEmail   = "verify_email"
	ResetPassword = "reset_password"
	TestEmail     = "test"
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
	rcpt, err := mail.ParseAddress(to)
	if err != nil {
		return fmt.Errorf("recipient %q: %w", to, err)
	}
	r, err := m.templates.Render(name, data)
	if err != nil {
		return err
	}
	msg := &Message{From: m.from, To: rcpt, Subject: r.Subject, Text: r.Text, HTML: r.HTML}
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
