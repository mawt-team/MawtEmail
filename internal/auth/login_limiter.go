package auth

import (
	"strings"
	"sync"
	"time"
)

const maxLoginLimiterEntries = 10000

type loginAttempt struct {
	failures    int
	lastFailure time.Time
	lockedUntil time.Time
}

// LoginLimiter is a bounded in-memory brute-force guard shared by mail protocols.
type LoginLimiter struct {
	mu       sync.Mutex
	attempts map[string]loginAttempt
}

func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{attempts: make(map[string]loginAttempt)}
}

func LoginLimitKey(ip, account string) string {
	return strings.TrimSpace(ip) + "\x00" + strings.ToLower(strings.TrimSpace(account))
}

func (l *LoginLimiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(now)
	a, ok := l.attempts[key]
	return !ok || !now.Before(a.lockedUntil)
}

func (l *LoginLimiter) Failure(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleanupLocked(now)
	a := l.attempts[key]
	if !a.lastFailure.IsZero() && now.Sub(a.lastFailure) > 15*time.Minute {
		a.failures = 0
	}
	a.failures++
	a.lastFailure = now
	if a.failures >= 5 {
		a.lockedUntil = now.Add(15 * time.Minute)
	}
	l.attempts[key] = a
}

func (l *LoginLimiter) Success(key string) {
	l.mu.Lock()
	delete(l.attempts, key)
	l.mu.Unlock()
}

func (l *LoginLimiter) cleanupLocked(now time.Time) {
	for key, a := range l.attempts {
		if now.Sub(a.lastFailure) > 30*time.Minute && !now.Before(a.lockedUntil) {
			delete(l.attempts, key)
		}
	}
	if len(l.attempts) < maxLoginLimiterEntries {
		return
	}
	var oldestKey string
	var oldest time.Time
	for key, a := range l.attempts {
		if oldestKey == "" || a.lastFailure.Before(oldest) {
			oldestKey, oldest = key, a.lastFailure
		}
	}
	delete(l.attempts, oldestKey)
}
