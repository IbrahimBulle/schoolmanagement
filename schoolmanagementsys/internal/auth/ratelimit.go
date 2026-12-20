package auth

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type rateEntry struct {
	count   int
	resetAt time.Time
}

// LoginLimiter tracks failed sign-in attempts in memory per key (IP and
// IP+identifier) and temporarily blocks brute force attempts.
type LoginLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateEntry
	max       int
	window    time.Duration
	lastSweep time.Time
}

func NewLoginLimiter(max int, window time.Duration) *LoginLimiter {
	return &LoginLimiter{entries: make(map[string]*rateEntry), max: max, window: window, lastSweep: time.Now()}
}

func (l *LoginLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	for key, entry := range l.entries {
		if now.After(entry.resetAt) {
			delete(l.entries, key)
		}
	}
}

// Blocked reports whether the key has reached the failure limit.
func (l *LoginLimiter) Blocked(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweepLocked(now)
	entry, ok := l.entries[key]
	if !ok {
		return false, 0
	}
	if now.After(entry.resetAt) {
		delete(l.entries, key)
		return false, 0
	}
	if entry.count >= l.max {
		return true, time.Until(entry.resetAt)
	}
	return false, 0
}

func (l *LoginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.sweepLocked(now)
	entry, ok := l.entries[key]
	if !ok || now.After(entry.resetAt) {
		l.entries[key] = &rateEntry{count: 1, resetAt: now.Add(l.window)}
		return
	}
	entry.count++
}

func (l *LoginLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

// ClientIP returns the client address from X-Forwarded-For when behind the
// bundled reverse proxy, otherwise the socket address.
func ClientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		first := strings.TrimSpace(strings.Split(forwarded, ",")[0])
		if first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
