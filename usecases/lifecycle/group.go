package lifecycle

import "sync"

type Group struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

func (g *Group) Go(f func()) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.wg.Go(f)
	return true
}

func (g *Group) Close() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.wg.Wait()
}

func (g *Group) Wait() { g.wg.Wait() }
