package httpapi

import (
	"sync"
	"time"
)

type rateWindow struct {
	start time.Time
	count int
}
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]rateWindow
}

func (l *RateLimiter) Allow(key string, now time.Time) bool { return l.AllowN(key, now, 10) }

func (l *RateLimiter) AllowN(key string, now time.Time, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = make(map[string]rateWindow)
	}
	for k, v := range l.entries {
		if now.Sub(v.start) >= time.Minute {
			delete(l.entries, k)
		}
	}
	v, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= 10000 {
			return false
		}
		v = rateWindow{start: now}
	}
	if v.count >= limit {
		return false
	}
	v.count++
	l.entries[key] = v
	return true
}
