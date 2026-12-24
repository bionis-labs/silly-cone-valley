package schedules

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	minSleep     = time.Second
	maxSleep     = time.Minute
	measureLimit = 20 * time.Second
	actionLimit  = 30 * time.Second
	saveLimit    = 10 * time.Second
	quitGrace    = 5 * time.Second
	maxReads     = 4
)

const projectGone = "the project of this schedule is gone: remove the schedule, or edit it in the desktop app"

var (
	errSlowFile = errors.New("the watched file took too long to read")
	errSlow     = errors.New("it took too long")
	errDropped  = errors.New("schedules: the schedule changed while it was read")
	tooMany     = fmt.Sprintf("%d goals of this schedule are not finished. Finish or cancel one.", domain.MaxUnfinishedScheduleGoals)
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
	adding    sync.Mutex
	acting    sync.Map
	telling   sync.Map
	delivered sync.Map
	stuck     sync.Map
	reads     chan struct{}
	mu        sync.Mutex
	busy      map[domain.ScheduleID]bool
	retry     map[domain.ScheduleID]time.Time
	kick      chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	start     sync.Once
	wg        sync.WaitGroup
}

func New(store Repository, files Files, goals Goals, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{store: store, files: files, goals: goals, env: env, log: slog.New(slog.DiscardHandler), reads: make(chan struct{}, maxReads), busy: map[domain.ScheduleID]bool{}, retry: map[domain.ScheduleID]time.Time{}, kick: make(chan struct{}, 1), ctx: ctx, cancel: cancel}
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
		s.dispatch(s.ctx, new(sync.WaitGroup))
		select {
		case <-s.env.After(s.sleep(s.ctx)):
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
	var steps sync.WaitGroup
	s.dispatch(ctx, &steps)
	steps.Wait()
	return s.sleep(ctx)
}

func (s *Service) dispatch(ctx context.Context, steps *sync.WaitGroup) {
	all, err := s.store.Schedules(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "schedules: they could not be read", "error", err)
		return
	}
	now := s.env.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, schedule := range all.Schedules {
		id := schedule.ID()
		if s.busy[id] || now.Before(s.retry[id]) {
			continue
		}
		s.busy[id] = true
		steps.Add(1)
		s.wg.Go(func() {
			defer steps.Done()
			s.run(ctx, schedule)
		})
	}
}

func (s *Service) run(ctx context.Context, schedule domain.Schedule) {
	worked, err := s.step(ctx, schedule)
	id := schedule.ID()
	s.mu.Lock()
	delete(s.busy, id)
	delete(s.retry, id)
	if err != nil && ctx.Err() == nil {
		s.retry[id] = s.env.Now().Add(maxSleep)
		s.log.WarnContext(ctx, "schedules: a pass over a schedule failed", "schedule", id.String(), "error", err)
	}
	s.mu.Unlock()
	if worked && err == nil {
		s.wake()
	}
}

func (s *Service) sleep(ctx context.Context) time.Duration {
	all, err := s.store.Schedules(ctx)
	if err != nil {
		return maxSleep
	}
	now, wait := s.env.Now(), maxSleep
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, schedule := range all.Schedules {
		next := schedule.Next(now, now.Location())
		if next.IsZero() || s.busy[schedule.ID()] && !next.After(now) {
			continue
		}
		if retry := s.retry[schedule.ID()]; retry.After(next) {
			next = retry
		}
		wait = min(wait, next.Sub(now))
	}
	return max(wait, minSleep)
}

func (s *Service) lock(id domain.ScheduleID) (unlock func()) {
	value, _ := s.acting.LoadOrStore(id, new(sync.Mutex))
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *Service) limited(ctx context.Context, limit time.Duration, do func(context.Context) error) error {
	call, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan error, 1)
	go func() {
		defer cancel()
		done <- do(call)
	}()
	expired, quit := s.env.After(limit), s.ctx.Done()
	for {
		select {
		case err := <-done:
			return err
		case <-expired:
			select {
			case err := <-done:
				return err
			default:
				cancel()
				return errSlow
			}
		case <-quit:
			quit, expired = nil, s.env.After(quitGrace)
		}
	}
}

func (s *Service) update(ctx context.Context, id domain.ScheduleID, change func(domain.Schedule) (domain.Schedule, []domain.Event, error)) error {
	return s.limited(ctx, saveLimit, func(ctx context.Context) error {
		_, err := s.store.UpdateSchedule(ctx, id, change)
		return err
	})
}

func (s *Service) step(ctx context.Context, seen domain.Schedule) (bool, error) {
	now := s.env.Now()
	settled, moved := seen.Settle(now)
	_, _, due := settled.Due(now, now.Location())
	var reading domain.ScheduleReading
	var readErr error
	if watch := seen.Spec().Watch(); due && watch != nil {
		reading, readErr = s.measure(ctx, watch)
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if due || moved {
		if err := s.advance(ctx, seen, reading, readErr); err != nil {
			return false, err
		}
	}
	return due || moved, s.deliver(ctx, seen.ID())
}

func (s *Service) measure(ctx context.Context, watch *domain.ScheduleWatch) (domain.ScheduleReading, error) {
	select {
	case s.reads <- struct{}{}:
	case <-ctx.Done():
		return domain.ScheduleReading{}, ctx.Err()
	}
	defer func() { <-s.reads }()
	key := fmt.Sprint(watch.Path, watch.Rules)
	if _, hung := s.stuck.Load(key); hung {
		return domain.ScheduleReading{}, errSlowFile
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type measured struct {
		reading domain.ScheduleReading
		err     error
	}
	done, now := make(chan measured, 1), s.env.Now()
	var returning sync.Mutex
	returned := false
	go func() {
		reading, err := s.files.Measure(ctx, watch.Path, watch.Rules, now)
		returning.Lock()
		returned = true
		s.stuck.Delete(key)
		returning.Unlock()
		done <- measured{reading, err}
	}()
	select {
	case m := <-done:
		return m.reading, m.err
	case <-s.env.After(measureLimit):
		returning.Lock()
		defer returning.Unlock()
		if !returned {
			s.stuck.Store(key, true)
		}
		return domain.ScheduleReading{}, errSlowFile
	case <-ctx.Done():
		return domain.ScheduleReading{}, ctx.Err()
	}
}

func unchanged(seen, current domain.Schedule) bool {
	return current.On() == seen.On() && reflect.DeepEqual(current.Spec(), seen.Spec())
}

func (s *Service) advance(ctx context.Context, seen domain.Schedule, reading domain.ScheduleReading, readErr error) error {
	defer s.lock(seen.ID())()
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
	err = s.update(ctx, seen.ID(), func(stored domain.Schedule) (domain.Schedule, []domain.Event, error) {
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
	}
	unfinished := 0
	if spec.Action() == domain.ActionGoal {
		if unfinished, err = s.goals.UnfinishedScheduled(ctx, current.ID(), goal); err != nil {
			return current, nil, err
		}
	}
	if readErr != nil {
		return current.Failed(readErr.Error(), now), nil, nil
	}
	checked, fires := current.Checked(run.Reading, unfinished > 0, now)
	switch {
	case !fires:
		return checked, nil, nil
	case unfinished >= domain.MaxUnfinishedScheduleGoals:
		return current.Failed(tooMany, now), nil, nil
	}
	if err := ctx.Err(); err != nil {
		return current, nil, err
	}
	run.Reading = checked.Progress().Reading
	fired, events, err := s.act(ctx, checked, goal, run)
	if err != nil {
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
	brief, data, err := domain.FrameScheduleRun(schedule, run, s.env.NewID)
	if err != nil {
		return schedule, nil, err
	}
	if spec := schedule.Spec(); spec.Action() == domain.ActionGoal {
		id := schedule.ID()
		if err := s.limited(ctx, actionLimit, func(ctx context.Context) error {
			return s.goals.SubmitScheduled(ctx, goal, spec.Project(), brief, data, id)
		}); err != nil {
			return schedule, nil, err
		}
	} else {
		schedule, goal = schedule.Sent().Wait(brief+data), ""
	}
	fired, events := schedule.Fired(goal, s.env.Now())
	return fired, events, nil
}

func (s *Service) deliver(ctx context.Context, id domain.ScheduleID) error {
	value, _ := s.telling.LoadOrStore(id, new(sync.Mutex))
	delivering := value.(*sync.Mutex)
	if !delivering.TryLock() {
		return nil
	}
	return s.limited(ctx, actionLimit, func(ctx context.Context) error {
		defer delivering.Unlock()
		return s.tell(ctx, id)
	})
}

func (s *Service) tell(ctx context.Context, id domain.ScheduleID) error {
	current, err := s.store.GetSchedule(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	waiting, failure := current.Progress().Waiting, current.Progress().Failure
	message, key := waiting, waiting
	if waiting == "" && current.Unreported() {
		if message, err = domain.FrameScheduleFailure(current, s.env.NewID); err != nil {
			return err
		}
		key = "failure " + failure
	}
	if message == "" || s.host == nil {
		s.delivered.Delete(id)
		return nil
	}
	settle := func(apply func(domain.Schedule) domain.Schedule) error {
		return s.update(ctx, id, func(stored domain.Schedule) (domain.Schedule, []domain.Event, error) {
			if progress := stored.Progress(); progress.Waiting != waiting || waiting == "" && progress.Failure != failure {
				return stored, nil, nil
			}
			return apply(stored), nil, nil
		})
	}
	if last, _ := s.delivered.Load(id); last != key {
		told, err := s.host.Tell(ctx, message)
		if err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "schedules: the host could not be told", "schedule", id.String(), "error", err)
			return settle(func(stored domain.Schedule) domain.Schedule {
				if waiting == "" {
					return stored.Reported()
				}
				return stored.Undelivered("the host could not be told: " + err.Error())
			})
		}
		if err != nil || !told {
			return err
		}
		s.delivered.Store(id, key)
	}
	sent := domain.Schedule.Sent
	if waiting == "" {
		sent = domain.Schedule.Reported
	}
	if err := settle(sent); err != nil {
		return err
	}
	s.delivered.Delete(id)
	return nil
}
