package verify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
	"github.com/bionis-labs/silly-cone-valley/usecases/lifecycle"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxStalledRunes = 900
	verifyGate      = "verify"
)

type Checker interface {
	Check(ctx context.Context, t domain.Task, project domain.Project, profile domain.GateProfile, known []domain.Receipt) ([]domain.Receipt, error)
}

type Reviewer interface {
	Review(ctx context.Context, req review.Request) (domain.Review, error)
}

type Rooms interface {
	ReviewSettled(ctx context.Context, t domain.Task, receipts []domain.Receipt) error
}

type Observer interface {
	Settled(ctx context.Context, t domain.Task)
}

type Service struct {
	repo     task.Repository
	checker  Checker
	env      task.Environment
	observer Observer
	reviewer Reviewer
	rooms    Rooms
	log      *slog.Logger
	ctx      context.Context
	cancel   context.CancelFunc
	group    lifecycle.Group
	mu       sync.Mutex
	running  map[domain.TaskID]bool

	breakersOn func() bool
}

func New(repo task.Repository, checker Checker, env task.Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		repo: repo, checker: checker, env: env, log: slog.New(slog.DiscardHandler),
		ctx: ctx, cancel: cancel, running: map[domain.TaskID]bool{},
	}
}

func (s *Service) WithObserver(observer Observer) *Service {
	s.observer = observer
	return s
}

func (s *Service) WithReviewer(reviewer Reviewer) *Service {
	s.reviewer = reviewer
	return s
}

func (s *Service) WithRooms(rooms Rooms) *Service {
	s.rooms = rooms
	return s
}

func (s *Service) WithBreakers(on func() bool) *Service {
	s.breakersOn = on
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

type gateChecker struct{ gates *gate.Service }

func NewChecker(gates *gate.Service) Checker { return gateChecker{gates: gates} }

func (c gateChecker) Check(ctx context.Context, t domain.Task, project domain.Project, profile domain.GateProfile, known []domain.Receipt) ([]domain.Receipt, error) {
	job := gate.HomeJob(t, project)
	job.Profile, job.Known = profile, known
	return c.gates.Run(ctx, job)
}

func (s *Service) Verify(ctx context.Context, id domain.TaskID) (domain.Task, error) {
	current, err := s.repo.GetTask(ctx, id)
	if err != nil {
		return domain.Task{}, err
	}
	if current.State() != domain.TaskStateVerifying {
		return current, nil
	}
	settled, err := s.settle(ctx, current)
	if err != nil {
		s.stall(ctx, current, err)
	}
	return settled, err
}

func (s *Service) settle(ctx context.Context, current domain.Task) (domain.Task, error) {
	id := current.ID()
	project, goal, err := s.contextOf(ctx, current)
	if err != nil {
		return domain.Task{}, err
	}
	profile := project.Profile(current.Kind(), current.Review())
	known, err := s.repo.Receipts(ctx, id)
	if err != nil {
		return domain.Task{}, err
	}
	made, checkErr := s.checker.Check(ctx, current, project, profile, known)
	if err := s.keep(ctx, made); err != nil {
		return domain.Task{}, errors.Join(checkErr, err)
	}
	history, err := task.WholeHistory(ctx, s.repo, id)
	if err != nil {
		return domain.Task{}, err
	}
	if frozen, done, err := s.watchGates(ctx, id, current.Submitted().Commit().String(), profile, history); err != nil || done {
		return frozen, err
	}
	if checkErr != nil {
		return domain.Task{}, fmt.Errorf("verify: run the checks: %w", checkErr)
	}
	all := slices.Concat(known, made)
	if choice, raise := domain.RaiseReview(current, history, all); raise {
		if current, err = s.repo.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
			return t.AskForReview(choice, s.env.Now())
		}); err != nil {
			return domain.Task{}, err
		}
	}
	reviewed, err := s.reviews(ctx, current, project, goal, all)
	if err != nil {
		return domain.Task{}, err
	}
	all = append(all, reviewed...)
	if s.rooms != nil && domain.NewestReviewIs(all, current.Submitted()) {
		if err := s.rooms.ReviewSettled(ctx, current, all); err != nil {
			return domain.Task{}, fmt.Errorf("verify: open the war room: %w", err)
		}
	}
	settled, err := s.repo.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Settle(project.Profile(t.Kind(), t.Review()), all, s.env.Now())
	})
	if err != nil {
		return domain.Task{}, err
	}
	if s.observer != nil {
		s.observer.Settled(ctx, settled)
	}
	return settled, nil
}

func (s *Service) contextOf(ctx context.Context, t domain.Task) (domain.Project, domain.Goal, error) {
	project, err := s.repo.GetProject(ctx, t.ProjectID())
	if err != nil || !t.InGoal() {
		return project, domain.Goal{}, err
	}
	goal, err := s.repo.GetGoal(ctx, t.GoalID())
	return project, goal, err
}

func (s *Service) keep(ctx context.Context, receipts []domain.Receipt) error {
	for _, r := range receipts {
		if err := s.repo.SaveReceipt(context.WithoutCancel(ctx), r, r.Recorded()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) reviews(ctx context.Context, t domain.Task, project domain.Project, goal domain.Goal, receipts []domain.Receipt) ([]domain.Receipt, error) {
	var made []domain.Receipt
	for {
		reviewed, err := s.review(ctx, t, project, goal, project.Profile(t.Kind(), t.Review()), slices.Concat(receipts, made))
		if errors.Is(err, review.ErrReviewNotNeeded) {
			if t, err = s.repo.GetTask(ctx, t.ID()); err == nil {
				continue
			}
		}
		if err != nil || len(reviewed) == 0 {
			return made, err
		}
		made = append(made, reviewed...)
	}
}

func (s *Service) review(ctx context.Context, t domain.Task, project domain.Project, goal domain.Goal, profile domain.GateProfile, receipts []domain.Receipt) ([]domain.Receipt, error) {
	pending := profile.Judge(t.Delivery(), receipts)
	if pending.Outcome != domain.JudgementPending {
		return nil, nil
	}
	i := slices.IndexFunc(profile.Gates(), func(g domain.Gate) bool { return g.ID() == pending.Gate && g.Kind() == domain.GateReview })
	if i < 0 {
		return nil, nil
	}
	gate := profile.Gates()[i]
	if s.reviewer == nil {
		return nil, fmt.Errorf("verify: the profile has a review gate and no reviewer is set up")
	}
	started := s.env.Now()
	verdict, err := s.reviewer.Review(ctx, review.Request{Task: t, Gate: gate, Subject: t.Submitted(), Repository: project.Home().Repository(), Goal: goal, Notes: domain.NotesOf(receipts, t.Delivery()), Places: review.PlacesOf(t, project)})
	if err != nil {
		return nil, gateFailure{gate: gate.ID(), cause: err}
	}
	receipt, err := domain.NewReviewReceipt(t.ID(), gate.ID(), t.Submitted(), verdict, started, s.env.Now())
	if err != nil {
		return nil, err
	}
	made := []domain.Receipt{receipt}
	return made, s.keep(ctx, made)
}

type gateFailure struct {
	gate  domain.GateID
	cause error
}

func (f gateFailure) Error() string { return "verify: review: " + f.cause.Error() }

func (f gateFailure) Unwrap() error { return f.cause }

func stallOf(cause error) (domain.GateID, string, error) {
	if failure, ok := errors.AsType[gateFailure](cause); ok {
		return failure.gate, failure.cause.Error(), nil
	}
	gate, err := domain.ParseGateID(verifyGate)
	return gate, cause.Error(), err
}

func (s *Service) stall(ctx context.Context, t domain.Task, cause error) {
	if ctx.Err() != nil || errors.Is(cause, context.Canceled) || errors.Is(cause, domain.ErrConflict) {
		return
	}
	gate, reason, err := stallOf(cause)
	if err != nil {
		return
	}
	reason = domain.ClipRunes(reason, maxStalledRunes)
	_, err = s.repo.UpdateTask(context.WithoutCancel(ctx), t.ID(), func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.CheckStalled(gate, reason, s.env.Now())
	})
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		s.log.WarnContext(ctx, "verify: the stalled check could not be noted on the task", "task", t.ID().String(), "error", err)
	}
}

func (s *Service) Queue(id domain.TaskID) {
	s.mu.Lock()
	if _, busy := s.running[id]; busy {
		s.running[id] = true
		s.mu.Unlock()
		return
	}
	s.running[id] = false
	s.mu.Unlock()
	started := s.group.Go(func() {
		for again := true; again; again = s.again(id) {
			if _, err := s.Verify(s.ctx, id); err != nil && !errors.Is(err, context.Canceled) {
				s.log.ErrorContext(s.ctx, "verify: the checks did not finish", "task", id.String(), "error", err)
			}
		}
	})
	if !started {
		s.mu.Lock()
		delete(s.running, id)
		s.mu.Unlock()
	}
}

func (s *Service) again(id domain.TaskID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[id] && s.ctx.Err() == nil {
		s.running[id] = false
		return true
	}
	delete(s.running, id)
	return false
}

func (s *Service) Recover(ctx context.Context) error {
	board, err := s.repo.Board(ctx)
	if err != nil {
		return err
	}
	for _, t := range board.Tasks {
		if t.State() == domain.TaskStateVerifying {
			s.Queue(t.ID())
		}
	}
	return nil
}

func (s *Service) Drain() {
	s.cancel()
	s.group.Close()
}

func (s *Service) Wait() { s.group.Wait() }
