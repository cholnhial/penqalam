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

	"github.com/cholnhial/penqalam/internal/server"
	"github.com/cholnhial/penqalam/web"
)

// version is stamped at build time: -ldflags "-X main.version=<commit>".
var version = "dev"

func main() {
	port := getenv("PORT", "8080")
	addr := net.JoinHostPort(os.Getenv("SERVER_ADDRESS"), port)

	static, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		log.Fatalf("embedded web app: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           server.New(static, version),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("penqalam %s listening on %s", version, addr)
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

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
