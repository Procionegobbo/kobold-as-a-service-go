package ratelimit

import (
	"testing"
	"time"
)

// A fake clock makes the test instant and deterministic: no time.Sleep.
type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newWithClock(c *clock) *Memory      { m := NewMemory(1, 1, time.Minute); m.now = c.now; return m }

func TestAllowOnePerSecond(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	m := newWithClock(c)

	if ok, _ := m.Allow("1.2.3.4"); !ok {
		t.Fatal("first request must pass")
	}
	ok, wait := m.Allow("1.2.3.4")
	if ok {
		t.Fatal("second request in the same second must be refused")
	}
	if wait <= 0 || wait > time.Second {
		t.Fatalf("retry after %v, want (0, 1s]", wait)
	}
	if ok, _ := m.Allow("5.6.7.8"); !ok {
		t.Fatal("another IP has its own bucket")
	}
	c.advance(time.Second)
	if ok, _ := m.Allow("1.2.3.4"); !ok {
		t.Fatal("after one second the request must pass again")
	}
}

// A refused request must not consume a token, otherwise a client that
// keeps retrying would never get through.
func TestRefusalDoesNotConsume(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	m := newWithClock(c)
	m.Allow("k")
	for i := 0; i < 10; i++ {
		m.Allow("k")
	}
	c.advance(time.Second)
	if ok, _ := m.Allow("k"); !ok {
		t.Fatal("refused requests consumed tokens")
	}
}

func TestCleanup(t *testing.T) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	m := newWithClock(c)
	m.Allow("old")
	c.advance(2 * time.Minute)
	m.Allow("new")
	m.Cleanup()
	if m.Len() != 1 {
		t.Fatalf("%d buckets left, want 1", m.Len())
	}
}
