package notifyprefs

import (
	"context"
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	Load(ctx context.Context) (domain.NotifyPrefs, bool, error)
	Save(ctx context.Context, prefs domain.NotifyPrefs) error
}

type Service struct {
	mu       sync.Mutex
	store    Store
	fallback domain.NotifyPrefs
}

func New(store Store, fallback domain.NotifyPrefs) *Service {
	return &Service{store: store, fallback: fallback}
}

func (s *Service) Get(ctx context.Context) (domain.NotifyPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prefs, found, err := s.store.Load(ctx)
	if err != nil {
		return domain.NotifyPrefs{}, fmt.Errorf("notifyprefs: read: %w", err)
	}
	if !found {
		return s.fallback, nil
	}
	return prefs, nil
}

func (s *Service) Set(ctx context.Context, disabled []string, quiet string) (domain.NotifyPrefs, error) {
	prefs, err := domain.NewNotifyPrefs(disabled, quiet)
	if err != nil {
		return domain.NotifyPrefs{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.store.Save(ctx, prefs); err != nil {
		return domain.NotifyPrefs{}, fmt.Errorf("notifyprefs: save: %w", err)
	}
	return prefs, nil
}
