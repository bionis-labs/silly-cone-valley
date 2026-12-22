package snooze

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Store interface {
	Snoozes(ctx context.Context) (domain.Snoozes, error)
	SaveSnoozes(ctx context.Context, s domain.Snoozes, events ...domain.Event) error
}

type Service struct {
	store Store
	needs func(context.Context) ([]domain.Need, error)
	slot  domain.StandupSlot
	now   func() time.Time
	log   *slog.Logger
	mu    sync.Mutex
}

func New(store Store, needs func(context.Context) ([]domain.Need, error), slot domain.StandupSlot, now func() time.Time) *Service {
	return &Service{store: store, needs: needs, slot: slot, now: now, log: slog.New(slog.DiscardHandler)}
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Snooze(ctx context.Context, key, choice string) (time.Time, error) {
	picked, err := domain.ParseSnoozeChoice(choice)
	if err != nil {
		return time.Time{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.needs(ctx)
	if err != nil {
		return time.Time{}, err
	}
	at := slices.IndexFunc(current, func(n domain.Need) bool { return n.Key == key })
	if at < 0 {
		return time.Time{}, &domain.ConflictError{Reason: "that is not waiting for you now"}
	}
	if !domain.Snoozable(current[at].Kind) {
		return time.Time{}, &domain.ConflictError{Reason: "that cannot be snoozed"}
	}
	now := s.now()
	until, ok := domain.SnoozeBeforeExpiry(domain.SnoozeUntil(now, picked, s.slot, now.Location()).UTC(), current[at].Expires, now)
	if !ok {
		return time.Time{}, &domain.ConflictError{Reason: "that request expires too soon to snooze"}
	}
	held, err := s.store.Snoozes(ctx)
	if err != nil {
		return time.Time{}, err
	}
	held, ended := held.DropEnded(current, now)
	next, events := held.Snooze(key, until, now)
	if err := s.store.SaveSnoozes(ctx, next, append(ended, events...)...); err != nil {
		return time.Time{}, err
	}
	return until, nil
}

func (s *Service) Wake(ctx context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, err := s.store.Snoozes(ctx)
	if err != nil {
		return err
	}
	next, events := held.Wake(key, s.now())
	if len(events) == 0 {
		return nil
	}
	return s.store.SaveSnoozes(ctx, next, events...)
}

func (s *Service) Active(ctx context.Context) (domain.Snoozes, error) {
	held, err := s.store.Snoozes(ctx)
	if err != nil {
		return domain.Snoozes{}, err
	}
	return domain.RestoreSnoozes(held.Active(s.now())), nil
}

func (s *Service) Visible(ctx context.Context, needs []domain.Need) ([]domain.Need, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	held, err := s.store.Snoozes(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	kept, ended := held.DropEnded(needs, now)
	if len(ended) > 0 {
		if err := s.store.SaveSnoozes(ctx, kept, ended...); err != nil {
			s.log.Warn("a snooze whose need is gone could not be dropped", "err", err)
		}
	}
	return kept.Without(needs, now), nil
}
