package memory

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) Owner(context.Context) (domain.Owner, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.owner, nil
}

func (s *Store) SaveOwner(_ context.Context, o domain.Owner, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.owner = o
	s.record(events)
	return nil
}
