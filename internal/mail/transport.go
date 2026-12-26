package mail

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Transport delivers an encoded message.
type Transport interface {
	Send(ctx context.Context, from, to string, msg []byte) error
}

// ErrUnavailable means the relay failed before a recipient was named: nothing was delivered, and
// nothing would be to anyone else, so it's safe to try again later.
var ErrUnavailable = errors.New("mail server unavailable")

// SMTP sends through an SMTP relay (Mailjet). Port 587 upgrades with STARTTLS, which is
// required: credentials are never sent in the clear. Port 465 uses implicit TLS.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	Timeout  time.Duration // whole conversation; default 30s

	tls *tls.Config // tests: a server with its own certificate
}

func (s SMTP) Send(ctx context.Context, from, to string, msg []byte) error {
	timeout := s.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr := net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
	tlsConfig := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.tls != nil {
		tlsConfig = s.tls
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("%w: smtp dial %s: %w", ErrUnavailable, addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if s.Port == 465 {
		conn = tls.Client(conn, tlsConfig)
	}

	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("%w: smtp greeting: %w", ErrUnavailable, err)
	}
	defer c.Close()

	if s.Port != 465 {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("%w: smtp: server does not offer STARTTLS", ErrUnavailable)
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("%w: smtp starttls: %w", ErrUnavailable, err)
		}
	}
	if s.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return fmt.Errorf("%w: smtp auth: %w", ErrUnavailable, err)
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("%w: smtp MAIL FROM: %w", ErrUnavailable, err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("smtp RCPT TO: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp DATA: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp send: %w", err)
	}
	_ = c.Quit() // the server has the message; how it says goodbye doesn't matter
	return nil
}

// Log writes emails to a writer instead of sending them. Used in development and whenever
// MAIL_HOST is not set, so signup and reset links can be followed from the server log.
type Log struct{ W io.Writer }

func (l Log) Send(_ context.Context, from, to string, msg []byte) error {
	log.New(l.W, "", log.LstdFlags).Printf("mail (not sent; MAIL_HOST unset) from %s to %s\n%s", from, to, readable(msg))
	return nil
}

// readable returns the subject and the decoded plain-text part, so links can be copied from
// the log; it falls back to the raw message if that can't be parsed.
func readable(msg []byte) string {
	m, err := mail.ReadMessage(bytes.NewReader(msg))
	if err != nil {
		return string(msg)
	}
	_, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil {
		return string(msg)
	}
	part, err := multipart.NewReader(m.Body, params["boundary"]).NextPart()
	if err != nil {
		return string(msg)
	}
	text, err := io.ReadAll(part)
	if err != nil {
		return string(msg)
	}
	return "Subject: " + m.Header.Get("Subject") + "\n\n" + strings.ReplaceAll(string(text), "\r\n", "\n")
}
