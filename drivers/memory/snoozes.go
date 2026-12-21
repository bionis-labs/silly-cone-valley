package memory

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) Snoozes(context.Context) (domain.Snoozes, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snoozes, nil
}

func (s *Store) SaveSnoozes(_ context.Context, snoozes domain.Snoozes, events ...domain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snoozes = snoozes
	s.record(events)
	return nil
}
