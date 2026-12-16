package sqlite

import (
	"context"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

const subscriberBuffer = 64

type subscriber struct {
	ch   chan feed.Entry
	once sync.Once
}

func (s *subscriber) close() { s.once.Do(func() { close(s.ch) }) }

type subscribers struct {
	mu   sync.Mutex
	subs map[*subscriber]struct{}
}

func newSubscribers() *subscribers {
	return &subscribers{subs: map[*subscriber]struct{}{}}
}

func (b *subscribers) add(ctx context.Context) <-chan feed.Entry {
	sub := &subscriber{ch: make(chan feed.Entry, subscriberBuffer)}
	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()
	context.AfterFunc(ctx, func() {
		b.mu.Lock()
		delete(b.subs, sub)
		b.mu.Unlock()
		sub.close()
	})
	return sub.ch
}

func (b *subscribers) publish(entries []feed.Entry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range entries {
		for sub := range b.subs {
			select {
			case sub.ch <- e:
			default:
				delete(b.subs, sub)
				sub.close()
			}
		}
	}
}

func (b *subscribers) closeAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for sub := range b.subs {
		delete(b.subs, sub)
		sub.close()
	}
}
