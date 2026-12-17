package update

import (
	"context"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	FreshFor        = time.Minute
	checkDeadline   = 20 * time.Second
	upgradeDeadline = 15 * time.Minute
)

type Releases interface {
	Latest(ctx context.Context) (domain.AppVersion, error)
}

type Upgrader interface {
	Upgrade(ctx context.Context) error
}

type Phase string

const (
	Idle      Phase = "idle"
	Upgrading Phase = "upgrading"
	Upgraded  Phase = "upgraded"
	Failed    Phase = "failed"
)

type Status struct {
	Current   string
	Latest    string
	Available bool
	Phase     Phase
	Failure   string
}

type Service struct {
	releases Releases
	upgrader Upgrader
	now      func() time.Time
	label    string
	current  domain.AppVersion
	known    bool

	mu        sync.Mutex
	latest    domain.AppVersion
	seen      bool
	checkedAt time.Time
	installed domain.AppVersion
	phase     Phase
	failure   string
}

func New(current string, releases Releases, upgrader Upgrader, now func() time.Time) *Service {
	version, err := domain.ParseAppVersion(current)
	return &Service{releases: releases, upgrader: upgrader, now: now, label: current, current: version, known: err == nil, phase: Idle}
}

func (s *Service) Status(ctx context.Context) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.check(ctx)
	return s.view()
}

func (s *Service) Upgrade(ctx context.Context) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.phase == Upgrading {
		return Status{}, &domain.ConflictError{Reason: "the update is already running"}
	}
	s.check(ctx)
	if !s.view().Available {
		return Status{}, &domain.ValidationError{Field: "update", Reason: "there is no newer version to install"}
	}
	s.phase, s.failure = Upgrading, ""
	go s.install(s.latest)
	return s.view(), nil
}

func (s *Service) check(ctx context.Context) {
	if !s.known || (!s.checkedAt.IsZero() && s.now().Sub(s.checkedAt) < FreshFor) {
		return
	}
	s.checkedAt = s.now()
	ctx, cancel := context.WithTimeout(ctx, checkDeadline)
	defer cancel()
	if latest, err := s.releases.Latest(ctx); err == nil {
		s.latest, s.seen = latest, true
	}
}

func (s *Service) install(target domain.AppVersion) {
	ctx, cancel := context.WithTimeout(context.Background(), upgradeDeadline)
	defer cancel()
	err := s.upgrader.Upgrade(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.phase, s.failure = Failed, err.Error()
		return
	}
	s.phase, s.installed = Upgraded, target
}

func (s *Service) view() Status {
	have := s.current
	if s.installed.Newer(have) {
		have = s.installed
	}
	view := Status{Current: s.label, Phase: s.phase, Failure: s.failure}
	if s.seen {
		view.Latest = s.latest.String()
		view.Available = s.latest.Newer(have)
	}
	return view
}
