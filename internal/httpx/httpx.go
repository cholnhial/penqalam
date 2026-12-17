// Package httpx holds the JSON API plumbing shared by every handler: responses, errors,
// request decoding, the same-origin write guard, and per-key rate limiting.
package httpx

import (
	"encoding/json"
	"log"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// MaxBody caps JSON request bodies.
const MaxBody = 16 << 10

// JSON writes v with status. API responses are never cached.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Error writes {"error": code, "message": message}; message is shown to people.
func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, map[string]string{"error": code, "message": message})
}

// Internal logs err and answers 500 without details.
func Internal(w http.ResponseWriter, what string, err error) {
	log.Printf("%s: %v", what, err)
	Error(w, http.StatusInternalServerError, "internal", "Something went wrong on our side. Try again in a moment.")
}

// Decode reads a JSON body into v, answering 400 itself when it can't.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		Error(w, http.StatusBadRequest, "bad_request", "The request could not be read.")
		return false
	}
	return true
}

// Guard protects state-changing endpoints: requests from another Origin are refused (with the
// SameSite cookie this stops cross-site forgery), bodies must be JSON, and are capped at MaxBody.
func Guard(origin string, next http.HandlerFunc) http.HandlerFunc {
	return GuardLimit(origin, MaxBody, next)
}

// GuardLimit is Guard with a different body cap, for the few endpoints that take more (a page
// photo).
func GuardLimit(origin string, limit int64, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != origin {
			Error(w, http.StatusForbidden, "bad_origin", "This request came from another site.")
			return
		}
		if r.ContentLength != 0 {
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				Error(w, http.StatusUnsupportedMediaType, "bad_request", "Send JSON.")
				return
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next(w, r)
	}
}

// Limiter keeps one token bucket per key (e.g. "login|203.0.113.7").
type Limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

func NewLimiter() *Limiter { return &Limiter{buckets: map[string]*bucket{}} }

// Allow takes one token from key's bucket (refilling one per every, holding at most burst).
func (l *Limiter) Allow(key string, every time.Duration, burst int, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{lim: rate.NewLimiter(rate.Every(every), burst)}
		l.buckets[key] = b
	}
	b.seen = now
	return b.lim.AllowN(now, 1)
}

// Prune forgets buckets not used since before; by then they have refilled anyway.
func (l *Limiter) Prune(before time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, b := range l.buckets {
		if b.seen.Before(before) {
			delete(l.buckets, k)
		}
	}
}

// TooMany answers 429.
func TooMany(w http.ResponseWriter) {
	Error(w, http.StatusTooManyRequests, "too_many_requests", "Too many attempts. Wait a few minutes and try again.")
}

// ClientIP is the caller's address. Behind nginx every request comes from loopback, so only
// then is nginx's X-Real-IP trusted; a direct caller can't spoof it.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		if real := r.Header.Get("X-Real-IP"); net.ParseIP(real) != nil {
			return real
		}
	}
	return host
}
