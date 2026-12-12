// Package ratelimit is the in-memory driven adapter for ports.RateLimiter.
// It keeps one token bucket per key. A single instance only throttles the
// requests it sees: with several replicas behind a load balancer you would
// write another adapter (Redis, for example) for the same port.
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/Procionegobbo/kobold-as-a-service-go/internal/core/ports"
)

// Memory implements ports.RateLimiter with golang.org/x/time/rate.
type Memory struct {
	limit rate.Limit
	burst int
	ttl   time.Duration
	now   func() time.Time // replaceable in tests

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	lim      *rate.Limiter
	lastSeen time.Time
}

var _ ports.RateLimiter = (*Memory)(nil)

// NewMemory allows perSecond requests per second per key, with bursts of up
// to burst requests. Buckets idle for longer than ttl are forgotten by
// Cleanup, so the map does not grow forever.
func NewMemory(perSecond float64, burst int, ttl time.Duration) *Memory {
	return &Memory{
		limit:   rate.Limit(perSecond),
		burst:   burst,
		ttl:     ttl,
		now:     time.Now,
		buckets: make(map[string]*bucket),
	}
}

// Allow implements ports.RateLimiter.
func (m *Memory) Allow(key string) (bool, time.Duration) {
	now := m.now()
	m.mu.Lock()
	b, ok := m.buckets[key]
	if !ok {
		b = &bucket{lim: rate.NewLimiter(m.limit, m.burst)}
		m.buckets[key] = b
	}
	b.lastSeen = now
	m.mu.Unlock()

	// Reserve then cancel, instead of plain AllowN, so that a refusal can
	// tell the caller how long to wait (it becomes the Retry-After header).
	r := b.lim.ReserveN(now, 1)
	if !r.OK() {
		return false, time.Second
	}
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return false, d
	}
	return true, 0
}

// Cleanup forgets the buckets not used in the last ttl.
func (m *Memory) Cleanup() {
	cutoff := m.now().Add(-m.ttl)
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, b := range m.buckets {
		if b.lastSeen.Before(cutoff) {
			delete(m.buckets, k)
		}
	}
}

// Len returns the number of buckets currently tracked.
func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.buckets)
}

// RunCleanup calls Cleanup every interval until stop is closed. Run it in
// its own goroutine.
func (m *Memory) RunCleanup(interval time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			m.Cleanup()
		case <-stop:
			return
		}
	}
}
