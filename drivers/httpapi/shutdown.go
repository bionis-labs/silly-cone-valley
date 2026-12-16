package httpapi

import (
	"net"
	"net/http"
	"sync"
)

type unspokenConns struct {
	mu      sync.Mutex
	pending map[net.Conn]struct{}
	closing bool
}

func newUnspokenConns() *unspokenConns {
	return &unspokenConns{pending: map[net.Conn]struct{}{}}
}

func (u *unspokenConns) track(c net.Conn, state http.ConnState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if state != http.StateNew {
		delete(u.pending, c)
		return
	}
	if u.closing {
		c.Close()
		return
	}
	u.pending[c] = struct{}{}
}

func (u *unspokenConns) closeAll() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.closing = true
	for c := range u.pending {
		c.Close()
	}
	clear(u.pending)
}
