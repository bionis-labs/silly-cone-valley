package idempotency

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const maxKeyLength = 128

var ErrKeyReused = errors.New("idempotency: the key belongs to another request")

type Entry struct {
	Result []byte
	Digest domain.ArgsDigest
}

type Ledger interface {
	Lookup(ctx context.Context, key string) (Entry, bool, error)
	Record(ctx context.Context, key string, digest domain.ArgsDigest, result []byte) error
}

type Guard struct {
	ledger Ledger
	locks  sync.Map
}

func New(ledger Ledger) *Guard {
	return &Guard{ledger: ledger}
}

func (e Entry) answers(digest domain.ArgsDigest) ([]byte, error) {
	if e.Digest != digest {
		return nil, ErrKeyReused
	}
	return e.Result, nil
}

func (g *Guard) Recorded(ctx context.Context, key string, digest domain.ArgsDigest) (result []byte, found bool, err error) {
	if key == "" || len(key) > maxKeyLength {
		return nil, false, fmt.Errorf("%w: idempotency key must be 1 to %d characters", domain.ErrInvalid, maxKeyLength)
	}
	entry, found, err := g.ledger.Lookup(ctx, key)
	if err != nil {
		return nil, false, fmt.Errorf("idempotency: look up key: %w", err)
	}
	if !found {
		return nil, false, nil
	}
	result, err = entry.answers(digest)
	return result, err == nil, err
}

func (g *Guard) Once(ctx context.Context, key string, digest domain.ArgsDigest, do func(context.Context) ([]byte, error)) (result []byte, replayed bool, err error) {
	if key == "" || len(key) > maxKeyLength {
		return nil, false, fmt.Errorf("%w: idempotency key must be 1 to %d characters", domain.ErrInvalid, maxKeyLength)
	}
	lock, _ := g.locks.LoadOrStore(key, &sync.Mutex{})
	mu := lock.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()

	if entry, found, err := g.ledger.Lookup(ctx, key); err != nil {
		return nil, false, fmt.Errorf("idempotency: look up key: %w", err)
	} else if found {
		stored, err := entry.answers(digest)
		return stored, err == nil, err
	}
	result, err = do(ctx)
	if err != nil {
		return nil, false, err
	}
	// shortcut: the effect and its ledger entry are two writes and key locks are never freed, put both behind one store transaction and evict old keys when commands run for weeks
	if err := g.ledger.Record(context.WithoutCancel(ctx), key, digest, result); err != nil {
		return nil, false, fmt.Errorf("idempotency: record result: %w", err)
	}
	return result, false, nil
}
