package fakeclock

import (
	"sync"
	"testing"
	"time"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type waiter struct {
	at time.Time
	ch chan time.Time
}

type Clock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []waiter
	calls   int
}

func New(start time.Time) *Clock { return &Clock{now: start} }

func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *Clock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	ch := make(chan time.Time, 1)
	c.waiters = append(c.waiters, waiter{at: c.now.Add(d), ch: ch})
	return ch
}

func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	kept := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(c.now) {
			kept = append(kept, w)
			continue
		}
		w.ch <- c.now
	}
	c.waiters = kept
}

func (c *Clock) Calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls
}

func (c *Clock) Pump(t testing.TB, finished func() bool, step time.Duration, each func(i int)) {
	t.Helper()
	for i := 0; ; i++ {
		seen := c.Calls()
		c.Advance(step)
		if each != nil {
			each(i)
		}
		done := false
		eventually.Until(t, func() bool {
			done = finished()
			return done || c.Calls() > seen
		}, time.Minute, time.Millisecond, "the code under test finished or asked the clock again")
		if done {
			return
		}
	}
}
