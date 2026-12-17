package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	r.Header.Set("X-Real-IP", "203.0.113.9")
	if got := ClientIP(r); got != "203.0.113.9" {
		t.Errorf("behind nginx: %s", got)
	}
	r.RemoteAddr = "198.51.100.7:5000" // not loopback: the header is ignored
	if got := ClientIP(r); got != "198.51.100.7" {
		t.Errorf("direct: %s", got)
	}
}

func TestGuard(t *testing.T) {
	h := Guard("https://penqalam.com", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	do := func(method, ct, origin, body string) int {
		r := httptest.NewRequest(method, "/", strings.NewReader(body))
		if ct != "" {
			r.Header.Set("Content-Type", ct)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec.Code
	}
	if c := do("POST", "application/json", "https://penqalam.com", "{}"); c != 204 {
		t.Errorf("same origin = %d", c)
	}
	if c := do("DELETE", "", "", ""); c != 204 {
		t.Errorf("bodyless delete = %d", c)
	}
	if c := do("POST", "application/json", "https://evil.example", "{}"); c != 403 {
		t.Errorf("other origin = %d", c)
	}
	if c := do("POST", "text/plain", "", "{}"); c != 415 {
		t.Errorf("not JSON = %d", c)
	}
}

func TestLimiter(t *testing.T) {
	l := NewLimiter()
	now := time.Now()
	for i := 0; i < 3; i++ {
		if !l.Allow("k", time.Minute, 3, now) {
			t.Fatal("within burst")
		}
	}
	if l.Allow("k", time.Minute, 3, now) {
		t.Fatal("burst exceeded")
	}
	if !l.Allow("other", time.Minute, 3, now) {
		t.Fatal("keys are independent")
	}
	if !l.Allow("k", time.Minute, 3, now.Add(time.Minute)) {
		t.Fatal("refills over time")
	}
	l.Prune(now.Add(2 * time.Minute))
	if len(l.buckets) != 0 {
		t.Fatal("prune")
	}
}
