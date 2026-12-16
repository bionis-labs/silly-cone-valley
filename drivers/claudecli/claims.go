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

func (c *claims) acquire(dir string, shared bool) (*claim, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for other := range c.live {
		if overlaps(other.dir, dir) && !(shared && other.shared) {
			return nil, false
		}
	}
	mine := &claim{dir: dir, shared: shared}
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
		if other != except && overlaps(other.dir, dir) {
			return true
		}
	}
	return false
}
