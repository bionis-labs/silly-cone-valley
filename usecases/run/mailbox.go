package run

import (
	"context"
	"sync"
)

type mailbox struct {
	mu      sync.Mutex
	pending []func(*actor) bool
	wake    chan struct{}
}

func newMailbox() *mailbox { return &mailbox{wake: make(chan struct{}, 1)} }

func (m *mailbox) post(message func(*actor) bool) {
	m.mu.Lock()
	m.pending = append(m.pending, message)
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *mailbox) take() []func(*actor) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	taken := m.pending
	m.pending = nil
	return taken
}

type deltaHub struct {
	mu     sync.Mutex
	subs   map[chan Delta]struct{}
	closed bool
}

func newDeltaHub() *deltaHub { return &deltaHub{subs: map[chan Delta]struct{}{}} }

func (h *deltaHub) publish(d Delta) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- d:
		default:
			delete(h.subs, ch)
			close(ch)
		}
	}
}

func (h *deltaHub) subscribe(ctx context.Context) <-chan Delta {
	ch := make(chan Delta, deltaBuffer)
	h.mu.Lock()
	if h.closed {
		close(ch)
		h.mu.Unlock()
		return ch
	}
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	context.AfterFunc(ctx, func() { h.drop(ch) })
	return ch
}

func (h *deltaHub) drop(ch chan Delta) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

func (h *deltaHub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		delete(h.subs, ch)
		close(ch)
	}
}
