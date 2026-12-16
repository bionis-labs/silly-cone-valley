package runtimecheck

import (
	"context"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const defaultLookAgain = 30 * time.Second

type Inspector interface {
	Inspect(ctx context.Context) domain.RuntimeProbe
}

type Environment interface {
	After(d time.Duration) <-chan time.Time
}

type Service struct {
	inspector Inspector
	env       Environment
	every     time.Duration
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	probing   sync.Mutex
	mu        sync.Mutex
	latest    domain.RuntimeCheck
	reopened  func(was, now domain.RuntimeCheck)
	suspected bool
}

func New(inspector Inspector, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{inspector: inspector, env: env, every: defaultLookAgain, ctx: ctx, cancel: cancel}
}

func (s *Service) WithLookAgainEvery(every time.Duration) *Service {
	s.every = every
	return s
}

func (s *Service) WhenUsable(reopened func(was, now domain.RuntimeCheck)) *Service {
	s.reopened = reopened
	return s
}

func (s *Service) Latest() domain.RuntimeCheck {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest
}

func (s *Service) Refusal() string {
	latest := s.Latest()
	if !latest.Blocks() {
		return ""
	}
	return latest.Reason()
}

func (s *Service) Check(ctx context.Context) domain.RuntimeCheck {
	s.probing.Lock()
	defer s.probing.Unlock()
	next := domain.JudgeRuntime(s.inspector.Inspect(ctx))
	s.mu.Lock()
	before := s.latest
	s.latest = next
	s.mu.Unlock()
	if before.Checked() && before.Blocks() && !next.Blocks() && s.reopened != nil {
		s.reopened(before, next)
	}
	return next
}

func (s *Service) Suspect() {
	s.mu.Lock()
	if s.suspected || s.ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	s.suspected = true
	s.wg.Go(func() {
		defer func() {
			s.mu.Lock()
			s.suspected = false
			s.mu.Unlock()
		}()
		s.Check(s.ctx)
	})
	s.mu.Unlock()
}

func (s *Service) Watch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return
	}
	s.wg.Go(func() {
		for {
			select {
			case <-s.env.After(s.every):
				if s.Latest().Blocks() {
					s.Check(s.ctx)
				}
			case <-s.ctx.Done():
				return
			}
		}
	})
}

func (s *Service) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}
