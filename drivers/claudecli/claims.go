package claudecli

import "sync"

type claim struct {
	dir    string
	shared bool
}

type claims struct {
	mu   sync.Mutex
	live map[*claim]struct{}
}

func newClaims() *claims { return &claims{live: map[*claim]struct{}{}} }

func overlaps(a, b string) bool { return within(a, b) || within(b, a) }

func (c *claim) sharedAround(dir string) bool { return c.shared && c.dir != dir && within(c.dir, dir) }

func (c *claim) bars(other *claim) bool {
	return overlaps(c.dir, other.dir) && !(c.shared && other.shared) && !c.sharedAround(other.dir) && !other.sharedAround(c.dir)
}

func (c *claims) acquire(dir string, shared bool) (*claim, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	mine := &claim{dir: dir, shared: shared}
	for other := range c.live {
		if mine.bars(other) {
			return nil, false
		}
	}
	c.live[mine] = struct{}{}
	return mine, true
}

func (c *claims) release(mine *claim) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.live, mine)
}

func (c *claims) busy(dir string, except *claim) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for other := range c.live {
		if other != except && overlaps(other.dir, dir) && !other.sharedAround(dir) {
			return true
		}
	}
	return false
}
