package weather

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	FreshFor       = 30 * time.Minute
	FailedFor      = 5 * time.Minute
	lookupDeadline = 20 * time.Second
)

type Store interface {
	Load(ctx context.Context) (domain.WeatherQuery, bool, error)
	Save(ctx context.Context, query domain.WeatherQuery) error
	Clear(ctx context.Context) error
}

type Source interface {
	Current(ctx context.Context, query domain.WeatherQuery) (domain.WeatherOutside, error)
}

type Report struct {
	Place   string
	Set     bool
	Outside *domain.WeatherOutside
}

type Service struct {
	store  Store
	source Source
	now    func() time.Time

	mu    sync.Mutex
	cache cached
}

type cached struct {
	query   string
	at      time.Time
	outside *domain.WeatherOutside
	held    bool
}

func New(store Store, source Source, now func() time.Time) *Service {
	return &Service{store: store, source: source, now: now}
}

func (s *Service) Set(ctx context.Context, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cache = cached{}
	if text == "" {
		if err := s.store.Clear(ctx); err != nil {
			return "", fmt.Errorf("weather: clear: %w", err)
		}
		return "", nil
	}
	query, err := domain.ParseWeatherQuery(text)
	if err != nil {
		return "", err
	}
	if err := s.store.Save(ctx, query); err != nil {
		return "", fmt.Errorf("weather: save: %w", err)
	}
	return query.String(), nil
}

func (s *Service) Outside(ctx context.Context) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	query, set, err := s.store.Load(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("weather: read: %w", err)
	}
	if !set {
		return Report{}, nil
	}
	report := Report{Place: query.String(), Set: true}
	now := s.now()
	if s.cache.held && s.cache.query == query.String() && now.Sub(s.cache.at) < s.lifetime() {
		report.Outside = s.cache.outside
		return report, nil
	}
	lookup, cancel := context.WithTimeout(ctx, lookupDeadline)
	defer cancel()
	outside, err := s.source.Current(lookup, query)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return Report{}, ctx.Err()
		}
		s.cache = cached{query: query.String(), at: now, held: true}
		return report, nil
	}
	s.cache = cached{query: query.String(), at: now, outside: &outside, held: true}
	report.Outside = &outside
	return report, nil
}

func (s *Service) lifetime() time.Duration {
	if s.cache.outside == nil {
		return FailedFor
	}
	return FreshFor
}
