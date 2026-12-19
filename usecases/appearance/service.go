package appearance

import (
	"context"
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	Load(ctx context.Context) (domain.OwnerColours, bool, error)
	Save(ctx context.Context, colours domain.OwnerColours) error
}

type Service struct {
	mu    sync.Mutex
	store Store
}

func New(store Store) *Service { return &Service{store: store} }

func (s *Service) Colours(ctx context.Context) (domain.OwnerColours, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	colours, found, err := s.store.Load(ctx)
	if err != nil {
		return domain.OwnerColours{}, false, fmt.Errorf("appearance: read: %w", err)
	}
	return colours, found, nil
}

func (s *Service) Set(ctx context.Context, primary, accent, theme string) (domain.OwnerColours, error) {
	colours, err := domain.ParseOwnerColours(primary, accent, theme)
	if err != nil {
		return domain.OwnerColours{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.store.Save(ctx, colours); err != nil {
		return domain.OwnerColours{}, fmt.Errorf("appearance: save: %w", err)
	}
	return colours, nil
}
