package auth

import (
	"sync"
	"time"
)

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
