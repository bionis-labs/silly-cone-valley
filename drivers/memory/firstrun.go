package memory

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Store) FirstRun(context.Context) (domain.FirstRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.firstRun, nil
}

func (s *Store) SaveFirstRun(_ context.Context, f domain.FirstRun, events ...domain.Event) error {
	if !f.Closed() {
		return fmt.Errorf("%w: only a closed first run can be saved", domain.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.firstRun.Closed() {
		return nil
	}
	s.firstRun = f
	s.record(events)
	return nil
}
