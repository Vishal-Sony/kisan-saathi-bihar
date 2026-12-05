package web

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// limiter allows one event per key per window. It protects the paid call
// API from abuse; memory is bounded by pruning expired keys.
type limiter struct {
	mu     sync.Mutex
	window time.Duration
	last   map[string]time.Time
	now    func() time.Time
}

func newLimiter(window time.Duration, now func() time.Time) *limiter {
	return &limiter{window: window, last: map[string]time.Time{}, now: now}
}

func (l *limiter) allow(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	for k, at := range l.last {
		if t.Sub(at) >= l.window {
			delete(l.last, k)
		}
	}
	for _, k := range keys {
		if _, busy := l.last[k]; busy {
			return false
		}
	}
	for _, k := range keys {
		l.last[k] = t
	}
	return true
}

// clientIP returns the visitor's address. Behind Render's proxy the last X-Forwarded-For
// entry is the one the proxy appended; earlier entries are client-controlled and ignored.
func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		parts := strings.Split(f, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimiter allows up to max events per key in each fixed window. It caps how
// fast one visitor can spend AI quota; expired windows are pruned on use.
type rateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	counts map[string]*windowCount
	now    func() time.Time
}

type windowCount struct {
	start time.Time
	n     int
}

func newRateLimiter(max int, window time.Duration, now func() time.Time) *rateLimiter {
	return &rateLimiter{max: max, window: window, counts: map[string]*windowCount{}, now: now}
}

func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	for k, c := range l.counts {
		if t.Sub(c.start) >= l.window {
			delete(l.counts, k)
		}
	}
	c, ok := l.counts[key]
	if !ok {
		c = &windowCount{start: t}
		l.counts[key] = c
	}
	if c.n >= l.max {
		return false
	}
	c.n++
	return true
}
