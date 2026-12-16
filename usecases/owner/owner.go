package owner

import (
	"context"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	Owner(ctx context.Context) (domain.Owner, error)
	SaveOwner(ctx context.Context, o domain.Owner, events ...domain.Event) error
}

type Service struct {
	store Store
	now   func() time.Time
	mu    sync.Mutex
}

func New(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now}
}

func (s *Service) Look(ctx context.Context) (domain.Look, error) {
	current, err := s.store.Owner(ctx)
	if err != nil {
		return domain.Look{}, err
	}
	return current.Look(), nil
}

func (s *Service) ChangeLook(ctx context.Context, parts *domain.LookParts) (domain.Look, error) {
	var look domain.Look
	if parts != nil {
		parsed, err := domain.ParseLook(*parts)
		if err != nil {
			return domain.Look{}, err
		}
		look = parsed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.store.Owner(ctx)
	if err != nil {
		return domain.Look{}, err
	}
	next, events := current.ChangeLook(look, s.now())
	if len(events) == 0 {
		return next.Look(), nil
	}
	if err := s.store.SaveOwner(ctx, next, events...); err != nil {
		return domain.Look{}, err
	}
	return next.Look(), nil
}
