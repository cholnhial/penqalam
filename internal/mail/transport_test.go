package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// relay is a mail server on this machine. It offers STARTTLS, refuses the commands that start
// with refuse, and hangs up without a word after taking a message when drop is set.
func relay(t *testing.T, refuse string, drop bool) SMTP {
	t.Helper()
	certs := httptest.NewTLSServer(nil)
	t.Cleanup(certs.Close)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { conn.Close() }()
		r := bufio.NewReader(conn)
		io.WriteString(conn, "220 fake ESMTP\r\n")
		offer := "250-fake\r\n250 STARTTLS\r\n"
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			switch {
			case refuse != "" && strings.HasPrefix(line, refuse):
				io.WriteString(conn, "550 refused\r\n")
			case strings.HasPrefix(line, "EHLO"):
				io.WriteString(conn, offer)
			case strings.HasPrefix(line, "STARTTLS"):
				io.WriteString(conn, "220 go\r\n")
				conn = tls.Server(conn, &tls.Config{Certificates: certs.TLS.Certificates})
				r, offer = bufio.NewReader(conn), "250-fake\r\n250 AUTH PLAIN\r\n"
			case strings.HasPrefix(line, "AUTH"):
				io.WriteString(conn, "235 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				io.WriteString(conn, "354 go\r\n")
				for line != ".\r\n" {
					if line, err = r.ReadString('\n'); err != nil {
						return
					}
				}
				io.WriteString(conn, "250 taken\r\n")
				if drop {
					return
				}
			case strings.HasPrefix(line, "QUIT"):
				io.WriteString(conn, "221 bye\r\n")
				return
			default:
				io.WriteString(conn, "250 ok\r\n")
			}
		}
	}()
	return SMTP{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Username: "u", Password: "p",
		Timeout: 5 * time.Second, tls: &tls.Config{InsecureSkipVerify: true}} // our own certificate
}

func send(s SMTP) error {
	return s.Send(context.Background(), "no-reply@penqalam.com", "reader@example.com", []byte("Subject: x\r\n\r\nx\r\n"))
}

// Only when nothing can have been delivered, to anyone, is the relay unavailable.
func TestUnavailable(t *testing.T) {
	for refuse, want := range map[string]bool{"STARTTLS": true, "AUTH": true, "MAIL": true, "RCPT": false, "DATA": false} {
		if err := send(relay(t, refuse, false)); err == nil || errors.Is(err, ErrUnavailable) != want {
			t.Errorf("%s refused: %v, unavailable should be %v", refuse, err, want)
		}
	}
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	if err := send(SMTP{Host: "127.0.0.1", Port: port}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("nobody listening: %v", err)
	}
}

func TestAcceptedIsSent(t *testing.T) {
	for _, drop := range []bool{false, true} {
		if err := send(relay(t, "", drop)); err != nil {
			t.Errorf("hung up after taking it (%v): %v", drop, err)
		}
	}
}
