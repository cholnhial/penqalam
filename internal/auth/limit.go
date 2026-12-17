package auth

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// limiter keeps one token bucket per key (e.g. "login|203.0.113.7").
type limiter struct {
	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

func newLimiter() *limiter { return &limiter{buckets: map[string]*bucket{}} }

func (l *limiter) allow(key string, every time.Duration, burst int, now time.Time) bool {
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

// prune forgets buckets not used since before; by then they have refilled anyway.
func (l *limiter) prune(before time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, b := range l.buckets {
		if b.seen.Before(before) {
			delete(l.buckets, k)
		}
	}
}

// cooldown allows one action per key per period, e.g. one email per address per minute.
type cooldown struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newCooldown() *cooldown { return &cooldown{last: map[string]time.Time{}} }

func (c *cooldown) allow(key string, period time.Duration, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.last[key]; ok && now.Sub(t) < period {
		return false
	}
	c.last[key] = now
	return true
}

func (c *cooldown) prune(before time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, t := range c.last {
		if t.Before(before) {
			delete(c.last, k)
		}
	}
}

// clientIP is the caller's address. Behind nginx every request comes from loopback, so only
// then is nginx's X-Real-IP trusted; a direct caller can't spoof it.
func clientIP(r *http.Request) string {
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
