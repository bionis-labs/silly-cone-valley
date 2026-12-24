package schedules

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	minSleep     = time.Second
	maxSleep     = time.Minute
	measureLimit = 20 * time.Second
)

const projectGone = "the project of this schedule is gone: edit the schedule or remove it"

var (
	errSlowFile = errors.New("the watched file took too long to read")
	errDropped  = errors.New("schedules: the schedule changed while it was read")
)

type Entry struct {
	Schedule domain.Schedule
	NextAt   time.Time
}

type List struct {
	AsOf    uint64
	Entries []Entry
}

type Service struct {
	store     Repository
	files     Files
	goals     Goals
	env       Environment
	host      Host
	folder    string
	log       *slog.Logger
	passing   sync.Mutex
	acting    sync.Mutex
	delivered map[domain.ScheduleID]string
	kick      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	start     sync.Once
	wg        sync.WaitGroup
}

func New(store Repository, files Files, goals Goals, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{store: store, files: files, goals: goals, env: env, log: slog.New(slog.DiscardHandler), delivered: map[domain.ScheduleID]string{}, kick: make(chan struct{}, 1), ctx: ctx, cancel: cancel}
}

func (s *Service) WithHost(host Host) *Service {
	s.host = host
	return s
}

func (s *Service) WithSignalsFolder(folder string) *Service {
	s.folder = folder
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) SignalsFolder() string { return s.folder }

func (s *Service) Start() {
	s.start.Do(func() { s.wg.Go(s.loop) })
}

func (s *Service) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Service) loop() {
	for s.ctx.Err() == nil {
		select {
		case <-s.env.After(s.Pass(s.ctx)):
		case <-s.kick:
		case <-s.ctx.Done():
		}
	}
}

func (s *Service) wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *Service) Pass(ctx context.Context) time.Duration {
	s.passing.Lock()
	defer s.passing.Unlock()
	all, err := s.store.Schedules(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "schedules: they could not be read", "error", err)
		return maxSleep
	}
	var steps sync.WaitGroup
	var failed atomic.Bool
	for _, schedule := range all.Schedules {
		steps.Go(func() {
			if err := s.step(ctx, schedule); err != nil && ctx.Err() == nil {
				failed.Store(true)
				s.log.WarnContext(ctx, "schedules: a pass over a schedule failed", "schedule", schedule.ID().String(), "error", err)
			}
		})
	}
	steps.Wait()
	if failed.Load() {
		return maxSleep
	}
	return s.sleep(ctx)
}

func (s *Service) sleep(ctx context.Context) time.Duration {
	all, err := s.store.Schedules(ctx)
	if err != nil {
		return maxSleep
	}
	now, wait := s.env.Now(), maxSleep
	for _, schedule := range all.Schedules {
		if next := schedule.Next(now, now.Location()); !next.IsZero() {
			wait = min(wait, next.Sub(now))
		}
	}
	return max(wait, minSleep)
}

func (s *Service) step(ctx context.Context, seen domain.Schedule) error {
	now := s.env.Now()
	settled, moved := seen.Settle(now)
	_, _, due := settled.Due(now, now.Location())
	var reading domain.ScheduleReading
	var readErr error
	if watch := seen.Spec().Watch(); due && watch != nil {
		reading, readErr = s.measure(ctx, watch)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	s.acting.Lock()
	defer s.acting.Unlock()
	if due || moved {
		if err := s.advance(ctx, seen, reading, readErr); err != nil {
			return err
		}
	}
	return s.deliver(ctx, seen.ID())
}

func (s *Service) measure(ctx context.Context, watch *domain.ScheduleWatch) (domain.ScheduleReading, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type measured struct {
		reading domain.ScheduleReading
		err     error
	}
	done, now := make(chan measured, 1), s.env.Now()
	go func() {
		reading, err := s.files.Measure(ctx, watch.Path, watch.Rules, now)
		done <- measured{reading, err}
	}()
	select {
	case m := <-done:
		return m.reading, m.err
	case <-s.env.After(measureLimit):
		return domain.ScheduleReading{}, errSlowFile
	case <-ctx.Done():
		return domain.ScheduleReading{}, ctx.Err()
	}
}

func unchanged(seen, current domain.Schedule) bool {
	return current.On() == seen.On() && reflect.DeepEqual(current.Spec(), seen.Spec())
}

func (s *Service) advance(ctx context.Context, seen domain.Schedule, reading domain.ScheduleReading, readErr error) error {
	current, err := s.store.GetSchedule(ctx, seen.ID())
	if errors.Is(err, domain.ErrNotFound) || err == nil && !unchanged(seen, current) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.env.Now()
	current, _ = current.Settle(now)
	next, events := current, []domain.Event(nil)
	if at, late, due := current.Due(now, now.Location()); due {
		run := domain.ScheduleRun{Reading: reading, Due: at.In(now.Location()), Late: late, Skipped: current.Skipped(now, now.Location())}
		if next, events, err = s.judge(ctx, current, current.GoalIDFor(at), run, readErr); err != nil {
			return err
		}
	}
	_, err = s.store.UpdateSchedule(ctx, seen.ID(), func(stored domain.Schedule) (domain.Schedule, []domain.Event, error) {
		if !unchanged(seen, stored) {
			return stored, nil, errDropped
		}
		return next, events, nil
	})
	if errors.Is(err, errDropped) || errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Service) judge(ctx context.Context, current domain.Schedule, goal domain.GoalID, run domain.ScheduleRun, readErr error) (domain.Schedule, []domain.Event, error) {
	now, spec := s.env.Now(), current.Spec()
	there, err := s.projectThere(ctx, spec.Project())
	switch {
	case err != nil:
		return current, nil, err
	case !there:
		return current.Failed(projectGone, now), nil, nil
	case readErr != nil:
		return current.Failed(readErr.Error(), now), nil, nil
	}
	open := false
	if watch := spec.Watch(); watch != nil && watch.Repeat == domain.RepeatNoOpenGoal {
		if open, err = s.goals.OpenScheduled(ctx, current.ID(), goal); err != nil {
			return current, nil, err
		}
	}
	checked, fires := current.Checked(run.Reading, open, now)
	if !fires {
		return checked, nil, nil
	}
	run.Reading = checked.Progress().Reading
	fired, events, err := s.act(ctx, checked, goal, run)
	switch {
	case ctx.Err() != nil:
		return current, nil, ctx.Err()
	case err != nil:
		return current.Failed("the schedule could not run: "+err.Error(), now), nil, nil
	}
	return fired, events, nil
}

func (s *Service) projectThere(ctx context.Context, project domain.ProjectID) (bool, error) {
	if project == "" {
		return true, nil
	}
	return s.goals.HasProject(ctx, project)
}

func (s *Service) act(ctx context.Context, schedule domain.Schedule, goal domain.GoalID, run domain.ScheduleRun) (domain.Schedule, []domain.Event, error) {
	text, err := domain.FrameScheduleRun(schedule, run, s.env.NewID)
	if err != nil {
		return schedule, nil, err
	}
	if spec := schedule.Spec(); spec.Action() == domain.ActionGoal {
		if err := s.goals.SubmitScheduled(ctx, goal, spec.Project(), text, schedule.ID()); err != nil {
			return schedule, nil, err
		}
	} else {
		schedule, goal = schedule.Sent().Wait(text), ""
	}
	fired, events := schedule.Fired(goal, s.env.Now())
	return fired, events, nil
}

func (s *Service) deliver(ctx context.Context, id domain.ScheduleID) error {
	current, err := s.store.GetSchedule(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	message, key, done := current.Progress().Waiting, current.Progress().Waiting, domain.Schedule.Sent
	if message == "" && current.Unreported() {
		if message, err = domain.FrameScheduleFailure(current, s.env.NewID); err != nil {
			return err
		}
		key, done = "failure", domain.Schedule.Reported
	}
	if message == "" || s.host == nil {
		delete(s.delivered, id)
		return nil
	}
	if s.delivered[id] != key {
		told, err := s.host.Tell(ctx, message)
		if err != nil || !told {
			return err
		}
		s.delivered[id] = key
	}
	if _, err := s.store.UpdateSchedule(ctx, id, func(stored domain.Schedule) (domain.Schedule, []domain.Event, error) {
		return done(stored), nil, nil
	}); err != nil {
		return err
	}
	delete(s.delivered, id)
	return nil
}
