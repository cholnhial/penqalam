package mail

import (
	"fmt"
	"os"
	"strconv"
)

// Config is read from the environment. On the server, the deploy workflow writes MAIL_HOST,
// MAIL_USERNAME and MAIL_PASSWORD from GitHub Actions secrets into /opt/penqalam/.env.
type Config struct {
	Host     string // MAIL_HOST, e.g. in-v3.mailjet.com; empty = log emails instead of sending
	Port     int    // MAIL_PORT, default 587 (STARTTLS); 465 uses implicit TLS
	Username string // MAIL_USERNAME
	Password string // MAIL_PASSWORD
	From     string // MAIL_FROM, default "Penqalam <no-reply@penqalam.com>"
	BaseURL  string // APP_BASE_URL, default https://penqalam.com; used for links in emails
}

// ConfigFromEnv reads Config from the environment, applying defaults.
func ConfigFromEnv() (Config, error) {
	c := Config{
		Host:     os.Getenv("MAIL_HOST"),
		Port:     587,
		Username: os.Getenv("MAIL_USERNAME"),
		Password: os.Getenv("MAIL_PASSWORD"),
		From:     envOr("MAIL_FROM", "Penqalam <no-reply@penqalam.com>"),
		BaseURL:  envOr("APP_BASE_URL", "https://penqalam.com"),
	}
	if p := os.Getenv("MAIL_PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n <= 0 || n > 65535 {
			return c, fmt.Errorf("MAIL_PORT %q is not a port number", p)
		}
		c.Port = n
	}
	return c, nil
}

// Enabled reports whether real sending is configured.
func (c Config) Enabled() bool { return c.Host != "" }

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
