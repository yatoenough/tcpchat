// Package ratelimit tracks failed attempts per key over a sliding window.
package ratelimit

import (
	"sync"
	"time"
)

// sweepThreshold is the number of tracked keys above which stale entries
// are purged, so keys that never come back do not accumulate forever.
const sweepThreshold = 10_000

type Limiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	now      func() time.Time
	failures map[string][]time.Time
}

// New returns a limiter that blocks a key after max failures within window.
func New(max int, window time.Duration) *Limiter {
	return &Limiter{
		max:      max,
		window:   window,
		now:      time.Now,
		failures: make(map[string][]time.Time),
	}
}

// Allowed reports whether key has had fewer than max failures within the window.
func (l *Limiter) Allowed(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.recent(key, l.now())) < l.max
}

// Fail records a failed attempt for key.
func (l *Limiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.failures[key] = append(l.recent(key, now), now)

	if len(l.failures) > sweepThreshold {
		for k := range l.failures {
			l.recent(k, now)
		}
	}
}

// recent drops expired failures for key and returns the remaining ones.
func (l *Limiter) recent(key string, now time.Time) []time.Time {
	times := l.failures[key]
	cutoff := now.Add(-l.window)

	i := 0
	for i < len(times) && !times[i].After(cutoff) {
		i++
	}
	times = times[i:]

	if len(times) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = times
	return times
}
