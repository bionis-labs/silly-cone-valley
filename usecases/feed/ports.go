package feed

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Entry struct {
	Seq   uint64
	Event domain.Event
}

type Log interface {
	After(ctx context.Context, seq uint64, limit int) ([]Entry, error)
	Subscribe(ctx context.Context) (<-chan Entry, error)
}
