package pullwatch

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	Interval     = 2 * time.Minute
	observeLimit = time.Minute
	logKept      = 100
	holdKept     = 50
	FreshFor     = 10 * time.Minute
)

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type Observation struct {
	Login string
	Pulls []domain.PullSight
}

type Source interface {
	Observe(ctx context.Context) (Observation, error)
}

type Host interface {
	Tell(ctx context.Context, text string) (delivered bool, err error)
}

type Settings struct {
	Watch       bool
	HostActs    bool
	PersonasAct bool
	Delivery    domain.DeliveryStage
}

type Store interface {
	Load(ctx context.Context) (Settings, bool, error)
	Save(ctx context.Context, settings Settings) error
}

type Logged struct {
	At      time.Time
	Kind    domain.PullEventKind
	Line    string
	Address string
	Told    bool
}

func (l Logged) Key() string {
	return fmt.Sprintf("github:%s:%s:%d", l.Kind, l.Address, l.At.Unix())
}

type Status struct {
	Settings  Settings
	Login     string
	CheckedAt time.Time
	Failure   string
	Open      int
	Events    []Logged
}

type Service struct {
	store  Store
	source Source
	host   Host
	env    Environment
	logger *slog.Logger

	mu       sync.Mutex
	known    map[domain.PullRef]domain.PullSight
	baseline bool
	login    string
	checked  time.Time
	failure  string
	held     []domain.PullEvent
	log      []Logged
	stop     chan struct{}
	done     chan struct{}
}

func New(store Store, source Source, host Host, env Environment) *Service {
	return &Service{store: store, source: source, host: host, env: env, logger: slog.New(slog.DiscardHandler), stop: make(chan struct{}), done: make(chan struct{})}
}

func (s *Service) WithLogger(logger *slog.Logger) *Service {
	s.logger = logger
	return s
}

func (s *Service) Settings(ctx context.Context) (Settings, error) {
	settings, _, err := s.store.Load(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("pullwatch: read the settings: %w", err)
	}
	settings.Delivery = cmp.Or(settings.Delivery, domain.DefaultDeliveryTarget)
	return settings, nil
}

func (s *Service) DeliveryTarget(ctx context.Context) domain.DeliveryStage {
	settings, err := s.Settings(ctx)
	if err != nil {
		return domain.DefaultDeliveryTarget
	}
	return settings.Delivery
}

func (s *Service) Configure(ctx context.Context, settings Settings) (Settings, error) {
	if _, err := domain.ParseDeliveryTarget(string(settings.Delivery)); err != nil {
		return Settings{}, err
	}
	if err := s.store.Save(ctx, settings); err != nil {
		return Settings{}, fmt.Errorf("pullwatch: save the settings: %w", err)
	}
	return settings, nil
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	open := 0
	for _, p := range s.known {
		if p.State == domain.PullOpen {
			open++
		}
	}
	return Status{Settings: settings, Login: s.login, CheckedAt: s.checked, Failure: s.failure, Open: open, Events: slices.Clone(s.log)}, nil
}

func (s *Service) Fresh() []Logged {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.env.Now()
	return slices.DeleteFunc(slices.Clone(s.log), func(l Logged) bool { return now.Sub(l.At) >= FreshFor })
}

func (s *Service) Start() *Service {
	go s.loop()
	return s
}

func (s *Service) Close() {
	select {
	case <-s.stop:
		return
	default:
		close(s.stop)
	}
	<-s.done
}

func (s *Service) loop() {
	defer close(s.done)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.stop
		cancel()
	}()
	for {
		if err := s.Poll(ctx); err != nil && ctx.Err() == nil {
			s.logger.Warn("pullwatch: the watch could not complete", "error", err)
		}
		select {
		case <-s.env.After(Interval):
		case <-s.stop:
			return
		}
	}
}

func (s *Service) Merged(address string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pull := range s.known {
		if pull.Address == address {
			return pull.State == domain.PullMerged
		}
	}
	return false
}

func (s *Service) Poll(ctx context.Context) error {
	settings, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if !settings.Watch {
		s.forget()
		return nil
	}
	look, cancel := context.WithTimeout(ctx, observeLimit)
	defer cancel()
	seen, err := s.source.Observe(look)
	if err != nil {
		s.fail(err)
		return fmt.Errorf("pullwatch: look at GitHub: %w", err)
	}
	s.absorb(seen)
	return s.deliver(ctx, settings)
}

func (s *Service) forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.known, s.baseline, s.held, s.failure = nil, false, nil, ""
}

func (s *Service) fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failure = err.Error()
	s.checked = s.env.Now()
}

func (s *Service) absorb(seen Observation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[domain.PullRef]domain.PullSight, len(seen.Pulls))
	now := s.env.Now()
	for _, pull := range seen.Pulls {
		prev, had := s.known[pull.Ref]
		pull.AuthoredByWatcher = pull.Author == seen.Login
		next[pull.Ref] = pull
		if !s.baseline {
			continue
		}
		var before *domain.PullSight
		if had {
			before = &prev
		}
		for _, event := range domain.DiffPull(before, pull, seen.Login) {
			s.held = append(s.held, event)
			s.log = append([]Logged{{At: now, Kind: event.Kind, Line: event.Line(), Address: event.Pull.Address}}, s.log...)
		}
	}
	s.known, s.baseline, s.login, s.checked, s.failure = next, true, seen.Login, now, ""
	if len(s.log) > logKept {
		s.log = s.log[:logKept]
	}
	if len(s.held) > holdKept {
		s.held = s.held[len(s.held)-holdKept:]
	}
}

func (s *Service) deliver(ctx context.Context, settings Settings) error {
	s.mu.Lock()
	held := slices.Clone(s.held)
	s.mu.Unlock()
	if len(held) == 0 {
		return nil
	}
	delivered, err := s.host.Tell(ctx, Briefing(held, settings))
	if err != nil {
		return fmt.Errorf("pullwatch: tell the host: %w", err)
	}
	if !delivered {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = s.held[min(len(held), len(s.held)):]
	for i := range s.log {
		if slices.ContainsFunc(held, func(e domain.PullEvent) bool { return e.Pull.Address == s.log[i].Address && e.Kind == s.log[i].Kind }) {
			s.log[i].Told = true
		}
	}
	return nil
}

func Briefing(events []domain.PullEvent, settings Settings) string {
	var b strings.Builder
	b.WriteString("GitHub activity the owner's watch just saw:\n")
	for _, e := range events {
		b.WriteString("- " + e.Line() + "\n")
	}
	if settings.HostActs {
		b.WriteString("\nThe owner lets you act on this yourself. For red checks, requested changes and merge conflicts on the owner's own pull requests, call pull_request_work with the pull request's address and a brief of what to fix: a persona does the work and it ends up on that pull request. When someone asks the owner for a review, read that pull request with pull_request_read and tell the owner what you found. For anything else, ask the owner first. Tell the owner what you did.")
		b.WriteString(reviewAdvice(settings))
	} else {
		b.WriteString("\nDo not start any work on this yourself. Tell the owner what happened and wait for their go-ahead.")
	}
	if settings.PersonasAct {
		b.WriteString("\nThe owner lets personas act on their pull requests without asking first: a finished fix is pushed to the pull request by the engine, with no click from the owner.")
	}
	return b.String()
}

func reviewAdvice(settings Settings) string {
	if settings.PersonasAct {
		return "\nYou may post your review yourself with pull_request_review, as a comment, an approval or a request for changes. Approve only when the checks are green and you have read the whole diff."
	}
	return "\nDo not post a review yourself: put the review text to the owner with owner_ask and let them decide."
}
