// Penqalam: one binary that serves the embedded web app and its JSON API.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/mail"
	"github.com/cholnhial/penqalam/internal/server"
	"github.com/cholnhial/penqalam/web"
)

// version is stamped at build time: -ldflags "-X main.version=<commit>".
var version = "dev"

func main() {
	mailCfg, err := mail.ConfigFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	// mail.New parses every email template, so a broken one stops startup rather than the
	// first signup.
	mailer, err := mail.New(mailCfg)
	if err != nil {
		log.Fatal(err)
	}

	// penqalam mail-test <address>: send one test email with the current settings and exit.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mail-test":
			if len(os.Args) != 3 {
				log.Fatal("usage: penqalam mail-test <address>")
			}
			mailTest(mailer, os.Args[2])
			return
		default:
			log.Fatalf("unknown command %q (commands: mail-test)", os.Args[1])
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dataDir := getenv("DATA_DIR", "data")
	database, err := db.Open(ctx, dataDir)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()

	authSvc, err := auth.New(database, mailer, auth.Config{BaseURL: mailCfg.BaseURL})
	if err != nil {
		log.Fatal(err)
	}
	go authSvc.RunCleanup(ctx, time.Hour)

	port := getenv("PORT", "8080")
	addr := net.JoinHostPort(os.Getenv("SERVER_ADDRESS"), port)

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("embedded web app: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(static, version, authSvc),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("penqalam %s listening on %s; base URL %s; data in %s; mail: %s",
			version, addr, mailCfg.BaseURL, dataDir, mailer.Describe())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func mailTest(m *mail.Mailer, to string) {
	host, _ := os.Hostname()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	log.Printf("sending a test email to %s via %s", to, m.Describe())
	if err := m.Send(ctx, to, mail.TestEmail, mail.TestData{Version: version, Host: host}); err != nil {
		log.Fatalf("mail-test: %v", err)
	}
	log.Print("sent")
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
