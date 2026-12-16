package firstrun

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	FirstRun(ctx context.Context) (domain.FirstRun, error)
	SaveFirstRun(ctx context.Context, f domain.FirstRun, events ...domain.Event) error
}

type Service struct {
	store Store
	now   func() time.Time
}

func New(store Store, now func() time.Time) *Service {
	return &Service{store: store, now: now}
}

type View struct {
	State string
}

func (s *Service) State(ctx context.Context) (View, error) {
	current, err := s.store.FirstRun(ctx)
	if err != nil {
		return View{}, err
	}
	return View{State: string(current.State())}, nil
}

func (s *Service) Close(ctx context.Context, how string) (View, error) {
	end, err := domain.ParseFirstRunEnd(how)
	if err != nil {
		return View{}, err
	}
	current, err := s.store.FirstRun(ctx)
	if err != nil {
		return View{}, err
	}
	closed, events := current.Close(end, s.now())
	if err := s.store.SaveFirstRun(ctx, closed, events...); err != nil {
		return View{}, err
	}
	return s.State(ctx)
}
