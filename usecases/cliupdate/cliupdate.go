package cliupdate

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	Every = time.Hour
	Tick  = time.Minute
)

type Runtime interface {
	Latest() domain.RuntimeCheck
	Check(ctx context.Context) domain.RuntimeCheck
}

type Updater interface {
	Update(ctx context.Context, binary string) error
}

type Quiet interface {
	WhileQuiet(ctx context.Context, kind domain.RuntimeKind, do func()) (bool, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type CLI struct {
	Kind             domain.RuntimeKind
	Runtime          Runtime
	SafeWhileRunning bool
}

type Status struct {
	At      time.Time
	Failure string
}

type Service struct {
	clis    []CLI
	updater Updater
	quiet   Quiet
	env     Environment
	on      func() bool
	log     *slog.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	mu       sync.Mutex
	started  bool
	statuses map[domain.RuntimeKind]Status
}

func New(clis []CLI, updater Updater, quiet Quiet, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{clis: clis, updater: updater, quiet: quiet, env: env, on: func() bool { return true }, log: slog.New(slog.DiscardHandler), ctx: ctx, cancel: cancel, statuses: map[domain.RuntimeKind]Status{}}
}

func (s *Service) WithSwitch(on func() bool) *Service {
	s.on = on
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) Status(kind domain.RuntimeKind) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statuses[kind]
}

func (s *Service) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.ctx.Err() != nil {
		return
	}
	s.started = true
	s.wg.Go(s.loop)
}

func (s *Service) Close() {
	s.mu.Lock()
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *Service) loop() {
	for {
		select {
		case <-s.env.After(Tick):
			s.pass()
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Service) pass() {
	for _, cli := range s.clis {
		if s.ctx.Err() != nil || !s.on() {
			return
		}
		if at := s.Status(cli.Kind).At; !at.IsZero() && s.env.Now().Sub(at) < Every {
			continue
		}
		if found := cli.Runtime.Latest(); !found.Checked() || found.State() == domain.RuntimeMissing {
			continue
		}
		if cli.SafeWhileRunning {
			s.update(cli)
			continue
		}
		if _, err := s.quiet.WhileQuiet(s.ctx, cli.Kind, func() { s.update(cli) }); err != nil && s.ctx.Err() == nil {
			s.log.WarnContext(s.ctx, "cliupdate: could not tell whether anyone is using "+cli.Kind.Label(), "error", err)
		}
	}
}

func (s *Service) update(cli CLI) {
	before := cli.Runtime.Latest()
	at := s.env.Now().Round(0)
	err := s.updater.Update(s.ctx, before.Binary())
	if s.ctx.Err() != nil {
		return
	}
	after := cli.Runtime.Check(s.ctx)
	status := Status{At: at}
	if err != nil {
		status.Failure = err.Error()
		s.log.WarnContext(s.ctx, "cliupdate: "+cli.Kind.Label()+" was not updated", "error", err)
	} else if after.Found() != before.Found() {
		s.log.InfoContext(s.ctx, "cliupdate: "+cli.Kind.Label()+" was updated", "from", before.Found(), "to", after.Found())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses[cli.Kind] = status
}
