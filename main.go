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
	"path/filepath"
	"syscall"
	"time"

	"github.com/cholnhial/penqalam/internal/auth"
	"github.com/cholnhial/penqalam/internal/backup"
	"github.com/cholnhial/penqalam/internal/books"
	"github.com/cholnhial/penqalam/internal/catalog"
	"github.com/cholnhial/penqalam/internal/db"
	"github.com/cholnhial/penqalam/internal/decode"
	"github.com/cholnhial/penqalam/internal/highlights"
	"github.com/cholnhial/penqalam/internal/kindle"
	"github.com/cholnhial/penqalam/internal/mail"
	"github.com/cholnhial/penqalam/internal/review"
	"github.com/cholnhial/penqalam/internal/secret"
	"github.com/cholnhial/penqalam/internal/server"
	"github.com/cholnhial/penqalam/internal/settings"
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

	dataDir := getenv("DATA_DIR", "data")

	// Subcommands:
	//   penqalam mail-test <address>  send one test email with the current settings
	//   penqalam backup               snapshot the database into DATA_DIR/backups (keeps 14)
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mail-test":
			if len(os.Args) != 3 {
				log.Fatal("usage: penqalam mail-test <address>")
			}
			mailTest(mailer, os.Args[2])
			return
		case "backup":
			runBackup(dataDir)
			return
		default:
			log.Fatalf("unknown command %q (commands: mail-test, backup)", os.Args[1])
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	// Book catalogs; empty settings mean the public APIs. Tests point the base URLs at a fake
	// or dead server.
	cat := catalog.New(catalog.Config{
		OpenLibraryURL:   os.Getenv("OPENLIBRARY_BASE_URL"),
		OpenLibraryCover: os.Getenv("OPENLIBRARY_COVERS_URL"),
		GoogleBooksURL:   os.Getenv("GOOGLE_BOOKS_BASE_URL"),
		GoogleBooksCover: os.Getenv("GOOGLE_BOOKS_COVERS_URL"),
		GoogleBooksKey:   os.Getenv("GOOGLE_BOOKS_API_KEY"),
		UserAgent:        "Penqalam/" + version + " (+https://penqalam.com)",
		CacheDir:         filepath.Join(dataDir, "cache", "covers"),
	})
	booksSvc := books.New(database, cat, authSvc)
	go booksSvc.RunCleanup(ctx, time.Hour)
	highlightsSvc := highlights.New(database, authSvc)
	go highlightsSvc.RunCleanup(ctx, time.Hour)
	// Importing from Kindle, for the readers KINDLE_IMPORT_USERS lists ("*" = everyone).
	kindleSvc := kindle.New(database, authSvc, booksSvc, os.Getenv("KINDLE_IMPORT_USERS"))
	go kindleSvc.Run(ctx)
	log.Printf("kindle import: %s", kindleSvc.Describe())

	// Page decoders that run on the server, with the reader's own key. Readers' keys are sealed
	// with DATA_DIR/secret.key, created on first start. OPENROUTER_BASE_URL points tests at a fake.
	box, err := secret.Load(dataDir)
	if err != nil {
		log.Fatalf("secret: %v", err)
	}
	reader := decode.NewOpenRouter(os.Getenv("OPENROUTER_BASE_URL"))
	decoders := decode.Registry{}
	decoders.Add(reader)
	settingsSvc := settings.New(database, box, decoders, reader, authSvc)
	// The community reader: Penqalam's shared OpenRouter key reads pages first (optional).
	if c := settings.NewCommunity(os.Getenv("OPENROUTER_COMMUNITY_API_KEY"), reader); c != nil {
		settingsSvc.UseCommunity(c)
		log.Printf("community reader on: %s, %d pages a reader a day", decode.CommunityModel, decode.CommunityDailyPages)
	}
	go settingsSvc.RunCleanup(ctx, time.Hour)
	reviewSvc := review.New(ctx, database, authSvc, settingsSvc)
	go reviewSvc.RunCleanup(ctx, time.Hour)
	reminders := review.Reminders{Mail: mailer, Box: box, BaseURL: mailCfg.BaseURL, PerDay: review.PerDay(os.Getenv("REVIEW_EMAILS_PER_DAY"))}
	reviewSvc.UseReminders(reminders)
	go reviewSvc.RunReminders(ctx, 15*time.Minute)
	log.Printf("review reminders: at most %d a day", reminders.PerDay)

	port := getenv("PORT", "8080")
	addr := net.JoinHostPort(os.Getenv("SERVER_ADDRESS"), port)

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("embedded web app: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(static, version, authSvc, booksSvc, highlightsSvc, settingsSvc, kindleSvc, reviewSvc),
		ReadHeaderTimeout: 10 * time.Second,
		// Long enough to upload a page photo and wait for OpenRouter to read it (up to 55 s, inside
		// nginx's 60 s proxy_read_timeout).
		ReadTimeout:  60 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("penqalam %s listening on %s; base URL %s; data in %s; mail: %s; catalogs: %s",
			version, addr, mailCfg.BaseURL, dataDir, mailer.Describe(), cat.Sources())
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

func runBackup(dataDir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	database, err := db.Open(ctx, dataDir)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer database.Close()
	path, err := backup.Run(ctx, database, filepath.Join(dataDir, "backups"), 14, time.Now())
	if err != nil {
		log.Fatalf("backup: %v", err)
	}
	log.Printf("backup written to %s", path)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
