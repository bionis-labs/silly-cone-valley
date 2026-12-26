package integrate

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
	"github.com/bionis-labs/silly-cone-valley/usecases/lifecycle"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxReportRunes        = 4000
	maxListedFiles        = 20
	maxMessageRunes       = 300
	maxTitleRunes         = 72
	maxStalledRunes       = 900
	maxCommitSubjectRunes = 80
	integrateGate         = "integrate"

	maxStoredPaths     = 50
	maxStoredPathRunes = 500
)

var errShipClaimed = fmt.Errorf("%w: this goal is already being shipped", domain.ErrConflict)

type Service struct {
	repo       task.Repository
	personas   task.Personas
	git        Git
	env        task.Environment
	lander     task.Lander
	pulls      PullRequests
	publisher  Publisher
	observer   Observer
	rooms      Rooms
	log        *slog.Logger
	ctx        context.Context
	cancel     context.CancelFunc
	group      lifecycle.Group
	mu         sync.Mutex
	running    map[domain.TaskID]struct{}
	locks      map[domain.GoalID]chan struct{}
	shipping   map[domain.GoalID]struct{}
	afterShip  func(ctx context.Context, g domain.Goal)
	afterReady func(ctx context.Context, g domain.Goal)
	afterFail  func(ctx context.Context, g domain.Goal)
	policy     PushPolicy
	failures   map[domain.GoalID]string
}

func New(repo task.Repository, git Git, env task.Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		repo: repo, git: git, env: env, log: slog.New(slog.DiscardHandler), ctx: ctx, cancel: cancel,
		running: map[domain.TaskID]struct{}{}, locks: map[domain.GoalID]chan struct{}{}, shipping: map[domain.GoalID]struct{}{}, failures: map[domain.GoalID]string{},
	}
}

func (s *Service) WithPersonas(personas task.Personas) *Service {
	s.personas = personas
	return s
}

func (s *Service) WithLander(lander task.Lander) *Service {
	s.lander = lander
	return s
}

func (s *Service) WithPullRequests(pulls PullRequests) *Service {
	s.pulls = pulls
	return s
}

func (s *Service) WithPublisher(publisher Publisher) *Service {
	s.publisher = publisher
	return s
}

func (s *Service) WithObserver(observer Observer) *Service {
	s.observer = observer
	return s
}

func (s *Service) AfterShip(after func(ctx context.Context, g domain.Goal)) *Service {
	s.afterShip = after
	return s
}

func (s *Service) AfterReady(after func(ctx context.Context, g domain.Goal)) *Service {
	s.afterReady = after
	return s
}

func (s *Service) AfterShipFailure(after func(ctx context.Context, g domain.Goal)) *Service {
	s.afterFail = after
	return s
}

func (s *Service) WithPushPolicy(policy PushPolicy) *Service {
	s.policy = policy
	return s
}

func (s *Service) WithRooms(rooms Rooms) *Service {
	s.rooms = rooms
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

func (s *Service) lockGoal(ctx context.Context, id domain.GoalID) (unlock func(), err error) {
	s.mu.Lock()
	gate, ok := s.locks[id]
	if !ok {
		gate = make(chan struct{}, 1)
		s.locks[id] = gate
	}
	s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (s *Service) Integrate(ctx context.Context, id domain.TaskID) (domain.Task, error) {
	current, err := s.repo.GetTask(ctx, id)
	if err != nil {
		return domain.Task{}, err
	}
	if !current.InGoal() {
		return domain.Task{}, fmt.Errorf("%w: a standalone task is pushed, not merged into a goal", domain.ErrConflict)
	}
	unlock, err := s.lockGoal(ctx, current.GoalID())
	if err != nil {
		return domain.Task{}, err
	}
	defer unlock()
	current, err = s.repo.GetTask(ctx, id)
	if err != nil {
		return domain.Task{}, err
	}
	switch current.State() {
	case domain.TaskStateDone:
		if _, err := s.Ready(ctx, current.GoalID()); err != nil {
			return domain.Task{}, err
		}
		return current, nil
	case domain.TaskStateVerified:
	default:
		return domain.Task{}, fmt.Errorf("%w: a %s task has nothing to merge", domain.ErrConflict, current.State())
	}
	goal, err := s.repo.GetGoal(ctx, current.GoalID())
	if err != nil {
		return domain.Task{}, err
	}
	if err := goal.Admits(id); err != nil {
		return domain.Task{}, err
	}
	done, err := s.deliver(ctx, current, goal)
	if err != nil {
		s.stall(ctx, current, err)
	}
	return done, err
}

func (s *Service) deliver(ctx context.Context, t domain.Task, goal domain.Goal) (domain.Task, error) {
	if t.Kind().InRepository() {
		return s.merge(ctx, t, goal)
	}
	return s.publish(ctx, t, goal)
}

func (s *Service) publish(ctx context.Context, t domain.Task, goal domain.Goal) (domain.Task, error) {
	if s.publisher == nil {
		return domain.Task{}, errors.New("integrate: this engine has nothing to publish research with")
	}
	record, err := s.publisher.Publish(ctx, t)
	if err != nil {
		if ctx.Err() != nil {
			return domain.Task{}, err
		}
		return domain.Task{}, fmt.Errorf("integrate: publish the report of the research task: %s", err)
	}
	done, err := s.repo.UpdateTask(context.WithoutCancel(ctx), t.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Publish(record, s.env.Now())
	})
	if err != nil {
		return domain.Task{}, err
	}
	finished, err := s.Ready(context.WithoutCancel(ctx), goal.ID())
	if err != nil {
		s.log.ErrorContext(ctx, "integrate: the goal could not be finished after its research was published", "goal", goal.ID().String(), "error", err)
		finished = goal
	}
	s.notify(ctx, done, finished)
	return done, nil
}

func (s *Service) stall(ctx context.Context, t domain.Task, cause error) {
	if ctx.Err() != nil || errors.Is(cause, domain.ErrConflict) {
		return
	}
	gate, err := domain.ParseGateID(integrateGate)
	if err != nil {
		return
	}
	_, err = s.repo.UpdateTask(context.WithoutCancel(ctx), t.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.CheckStalled(gate, domain.ClipRunes(cause.Error(), maxStalledRunes), s.env.Now())
	})
	if err != nil && !errors.Is(err, domain.ErrConflict) {
		s.log.WarnContext(ctx, "integrate: the stalled merge could not be noted on the task", "task", t.ID().String(), "error", err)
	}
}

type attempt struct {
	task     domain.Task
	goal     domain.Goal
	root     domain.RootID
	dir      string
	prev     domain.Subject
	verified domain.GitHash
	several  bool
}

func (a attempt) ofRoot() string {
	if !a.several {
		return ""
	}
	return " of the root " + a.root.String()
}

func (a attempt) roomRoot() domain.RootID {
	if !a.several {
		return ""
	}
	return a.root
}

type merged struct {
	attempt
	result MergeResult
}

func (s *Service) attempts(ctx context.Context, t domain.Task, goal domain.Goal, project domain.Project) ([]attempt, error) {
	delivered := t.Delivery().Roots()
	var out []attempt
	for _, d := range delivered {
		if !d.Changed() || d.InFolder() {
			continue
		}
		root, ok := project.Root(d.Root)
		if !ok {
			return nil, fmt.Errorf("%w: the root %s this task changed is no longer in the project", domain.ErrConflict, d.Root)
		}
		dir, err := s.git.OpenGoalBranch(ctx, goal.Branch(), root.Repository(), goal.RootBaseOf(d.Root))
		if err != nil {
			return nil, fmt.Errorf("integrate: open the goal branch of the root %s: %w", d.Root, err)
		}
		prev, err := s.git.Tip(ctx, dir, goal.Branch())
		if err != nil {
			return nil, fmt.Errorf("integrate: read the goal tip of the root %s: %w", d.Root, err)
		}
		out = append(out, attempt{task: t, goal: goal, root: d.Root, dir: dir, prev: prev, verified: d.Subject.Commit(), several: len(delivered) > 1})
	}
	return out, nil
}

func (s *Service) merge(ctx context.Context, t domain.Task, goal domain.Goal) (domain.Task, error) {
	project, err := s.repo.GetProject(ctx, t.ProjectID())
	if err != nil {
		return domain.Task{}, err
	}
	attempts, err := s.attempts(ctx, t, goal, project)
	if err != nil {
		return domain.Task{}, err
	}
	merges := make([]merged, 0, len(attempts))
	for _, a := range attempts {
		result, err := s.git.Merge(ctx, MergeRequest{
			Root: a.dir, Branch: t.Branch(), Onto: a.prev, Verified: a.verified, Base: t.Pin().Base(a.root), Message: mergeMessage(goal, t), Attrs: goal.RootBaseOf(a.root),
		})
		switch {
		case errors.Is(err, ErrBranchMoved):
			return s.sendBack(ctx, a, movedReport(a), MergeResult{})
		case errors.Is(err, ErrForkMoved):
			return s.sendBack(ctx, a, forkReport(a), MergeResult{})
		case errors.Is(err, ErrUnrelatedHistory):
			return s.sendBack(ctx, a, unrelatedReport(a), MergeResult{})
		case err != nil:
			return domain.Task{}, fmt.Errorf("integrate: merge the task branch: %w", err)
		case result.Conflicted():
			return s.sendBack(ctx, a, conflictReport(a, result), result)
		}
		merges = append(merges, merged{attempt: a, result: result})
	}
	if len(merges) == 0 && !t.Delivery().InFolders() {
		return domain.Task{}, fmt.Errorf("%w: the task changed no root, so there is nothing to merge", domain.ErrConflict)
	}
	if len(merges) == 0 {
		return s.finish(ctx, t, goal)
	}
	if err := s.advance(ctx, t, goal, merges); err != nil {
		return domain.Task{}, err
	}
	for _, m := range merges {
		held, err := s.git.Contains(ctx, m.dir, goal.Branch(), m.verified)
		if err != nil {
			return domain.Task{}, fmt.Errorf("integrate: look for the verified commit on the goal branch: %w", err)
		}
		if !held {
			return domain.Task{}, fmt.Errorf("integrate: the goal branch%s does not hold the verified commit %s, the task is not marked merged", m.ofRoot(), m.verified)
		}
	}
	return s.finish(ctx, t, goal)
}

func (s *Service) finish(ctx context.Context, t domain.Task, goal domain.Goal) (domain.Task, error) {
	done, err := s.repo.UpdateTask(context.WithoutCancel(ctx), t.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.Merged(s.env.Now())
	})
	if err != nil {
		return domain.Task{}, err
	}
	readyGoal, err := s.Ready(context.WithoutCancel(ctx), goal.ID())
	if err != nil {
		s.log.ErrorContext(ctx, "integrate: the goal could not be marked ready to ship", "goal", goal.ID().String(), "error", err)
		readyGoal = goal
	}
	s.notify(ctx, done, readyGoal)
	return done, nil
}

func (s *Service) advance(ctx context.Context, t domain.Task, g domain.Goal, merges []merged) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now, err := s.repo.GetTask(ctx, t.ID())
	if err != nil {
		return err
	}
	if now.State() != domain.TaskStateVerified {
		return fmt.Errorf("%w: the task is %s now, so its merge is not applied", domain.ErrConflict, now.State())
	}
	goal, err := s.repo.GetGoal(ctx, g.ID())
	if err != nil {
		return err
	}
	if goal.State() != domain.GoalStateRunning {
		return fmt.Errorf("%w: the goal is %s now, so the merge is not applied", domain.ErrConflict, goal.State())
	}
	moves := slices.DeleteFunc(slices.Clone(merges), func(m merged) bool { return m.result.Contained })
	for _, m := range moves {
		if err := s.git.CanAdvance(ctx, m.dir, g.Branch(), m.prev.Commit(), m.result.Merged.Commit()); err != nil {
			return fmt.Errorf("integrate: the goal branch%s cannot move to the merge, so no goal branch was moved: %w", m.ofRoot(), err)
		}
	}
	for _, m := range moves {
		if err := s.git.Advance(context.WithoutCancel(ctx), m.dir, g.Branch(), m.prev.Commit(), m.result.Merged.Commit()); err != nil {
			return fmt.Errorf("integrate: move the goal branch%s to the merge: %w", m.ofRoot(), err)
		}
	}
	return nil
}

func (s *Service) sendBack(ctx context.Context, a attempt, report string, conflicted MergeResult) (domain.Task, error) {
	ctx = context.WithoutCancel(ctx)
	conflicts := storablePaths(conflicted.Conflicts)
	if err := s.askForRoom(ctx, a, conflicts, conflicted); err != nil {
		return domain.Task{}, err
	}
	back, err := s.repo.UpdateTask(ctx, a.task.ID(), func(current domain.Task) (domain.Task, []domain.Event, error) {
		return current.MergeFailedOn(a.root, report, conflicts, a.prev.Commit(), s.env.Now())
	})
	if err != nil {
		return domain.Task{}, err
	}
	s.notify(ctx, back, a.goal)
	return back, nil
}

func (s *Service) notify(ctx context.Context, t domain.Task, g domain.Goal) {
	if s.observer != nil {
		s.observer.Integrated(ctx, t, g)
	}
}

func (s *Service) Ready(ctx context.Context, id domain.GoalID) (domain.Goal, error) {
	goal, err := s.repo.GetGoal(ctx, id)
	if err != nil || goal.State() != domain.GoalStateRunning {
		return goal, err
	}
	tasks := make([]domain.GoalTaskOutcome, 0, len(goal.Tasks()))
	for _, taskID := range goal.Tasks() {
		t, err := s.repo.GetTask(ctx, taskID)
		if err != nil {
			return goal, err
		}
		tasks = append(tasks, domain.OutcomeOf(t))
	}
	ready, err := s.repo.UpdateGoal(ctx, id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Finish(tasks, s.env.Now())
	})
	if errors.Is(err, domain.ErrConflict) {
		return goal, nil
	}
	if err == nil && s.afterReady != nil {
		s.afterReady(context.WithoutCancel(ctx), ready)
	}
	if err == nil && s.shipsItself(ctx, ready) {
		s.shipByEngine(ready.ID())
	}
	return ready, err
}

func (s *Service) shipsItself(ctx context.Context, g domain.Goal) bool {
	return g.State() == domain.GoalStateReadyToShip && !g.PullTarget().IsZero() && s.policy != nil && s.policy.ShipPullRequestWork(ctx)
}

func (s *Service) shipByEngine(id domain.GoalID) {
	s.group.Go(func() {
		if _, err := s.Ship(s.ctx, id, domain.StagePushed); err != nil && !errors.Is(err, context.Canceled) {
			s.log.ErrorContext(s.ctx, "integrate: the engine could not push the work to the pull request", "goal", id.String(), "error", err)
			s.setShipFailure(id, err.Error())
			s.tellShipFailure(id, err)
		}
	})
}

func (s *Service) tellShipFailure(id domain.GoalID, cause error) {
	if s.afterFail == nil || errors.Is(cause, errShipClaimed) {
		return
	}
	if goal, err := s.repo.GetGoal(s.ctx, id); err == nil && goal.State() == domain.GoalStateReadyToShip {
		s.afterFail(s.ctx, goal)
	}
}

func (s *Service) ShipFailure(id domain.GoalID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.failures[id]
}

func (s *Service) setShipFailure(id domain.GoalID, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if text == "" {
		delete(s.failures, id)
		return
	}
	s.failures[id] = text
}

func (s *Service) Settled(_ context.Context, t domain.Task) {
	if t.InGoal() && t.State() == domain.TaskStateVerified {
		s.Queue(t.ID())
	}
}

func (s *Service) Queue(id domain.TaskID) {
	s.mu.Lock()
	if _, busy := s.running[id]; busy {
		s.mu.Unlock()
		return
	}
	s.running[id] = struct{}{}
	s.mu.Unlock()
	started := s.group.Go(func() {
		defer func() {
			s.mu.Lock()
			delete(s.running, id)
			s.mu.Unlock()
		}()
		if _, err := s.Integrate(s.ctx, id); err != nil && !errors.Is(err, context.Canceled) {
			s.log.ErrorContext(s.ctx, "integrate: the task was not delivered", "task", id.String(), "error", err)
		}
	})
	if !started {
		s.mu.Lock()
		delete(s.running, id)
		s.mu.Unlock()
	}
}

func (s *Service) Recover(ctx context.Context) error {
	board, err := s.repo.Board(ctx)
	if err != nil {
		return err
	}
	for _, t := range board.Tasks {
		if t.InGoal() && t.State() == domain.TaskStateVerified {
			s.Queue(t.ID())
		}
	}
	var errs []error
	for _, g := range board.Goals {
		if g.State() == domain.GoalStateRunning {
			_, err := s.Ready(ctx, g.ID())
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) Drain() {
	s.cancel()
	s.group.Close()
}

func (s *Service) Wait() { s.group.Wait() }

type ShipResult struct {
	Goal domain.Goal
	Note string
}

func (s *Service) deliveryTarget(ctx context.Context) domain.DeliveryStage {
	if s.policy == nil {
		return domain.DefaultDeliveryTarget
	}
	return s.policy.DeliveryTarget(ctx)
}

func (s *Service) Ship(ctx context.Context, id domain.GoalID, target domain.DeliveryStage) (ShipResult, error) {
	if !s.claimShip(id) {
		return ShipResult{}, errShipClaimed
	}
	defer s.releaseShip(id)
	goal, err := s.repo.GetGoal(ctx, id)
	if err != nil {
		return ShipResult{}, err
	}
	if goal.State() != domain.GoalStateReadyToShip && goal.State() != domain.GoalStateShipped {
		return ShipResult{}, fmt.Errorf("%w: a %s goal has nothing to ship", domain.ErrConflict, goal.State())
	}
	if goal.Published() {
		return ShipResult{}, fmt.Errorf("%w: a published goal has nothing to push", domain.ErrConflict)
	}
	if target == "" {
		target = s.deliveryTarget(ctx)
	}
	project, err := s.repo.GetProject(ctx, goal.ProjectID())
	if err != nil {
		return ShipResult{}, err
	}
	tasks, receipts, err := s.goalWork(ctx, goal)
	if err != nil {
		return ShipResult{}, err
	}
	unlock, err := s.lockGoal(ctx, id)
	if err != nil {
		return ShipResult{}, err
	}
	defer unlock()
	jobs, err := s.shipJobs(ctx, goal, project, tasks)
	if err != nil {
		return ShipResult{}, err
	}
	body := land.BuildGoalBody(goal, tasks, receipts, land.NamesOf(ctx, s.personas))
	landings := make([]domain.RootLanding, 0, len(jobs))
	notes := make([]land.RootNote, 0, len(jobs))
	for _, job := range jobs {
		landing, note, err := s.reach(ctx, goal, job, target, body)
		if err != nil {
			return ShipResult{}, fmt.Errorf("integrate: deliver the goal branch%s: %w", job.ofRoot(len(jobs)), err)
		}
		landings = append(landings, domain.RootLanding{Root: job.root.ID(), Landing: landing})
		notes = append(notes, land.RootNote{Root: job.root.ID(), Note: note})
	}
	if goal.State() == domain.GoalStateShipped && slices.Equal(landings, goal.Landings()) {
		return ShipResult{Goal: goal, Note: land.JoinNotes(notes)}, nil
	}
	shipped, err := s.repo.UpdateGoal(context.WithoutCancel(ctx), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		if g.State() == domain.GoalStateShipped {
			return g.Deliver(landings, s.env.Now())
		}
		return g.Ship(landings, s.env.Now())
	})
	if err != nil {
		return ShipResult{}, err
	}
	s.setShipFailure(id, "")
	if s.afterShip != nil && goal.State() == domain.GoalStateReadyToShip {
		s.afterShip(context.WithoutCancel(ctx), shipped)
	}
	return ShipResult{Goal: shipped, Note: land.JoinNotes(notes)}, nil
}

type shipJob struct {
	root    domain.Root
	landing domain.Landing
	tip     domain.GitHash
}

func (j shipJob) ofRoot(roots int) string {
	if roots < 2 {
		return ""
	}
	return " of the root " + j.root.ID().String()
}

func (s *Service) shipJobs(ctx context.Context, goal domain.Goal, project domain.Project, tasks []domain.Task) ([]shipJob, error) {
	if goal.State() == domain.GoalStateShipped {
		jobs := make([]shipJob, 0, len(goal.Landings()))
		for _, l := range goal.Landings() {
			root, ok := project.Root(l.Root)
			if !ok {
				return nil, fmt.Errorf("%w: the root %s of this goal is no longer in the project", domain.ErrConflict, l.Root)
			}
			jobs = append(jobs, shipJob{root: root, landing: l.Landing})
		}
		return jobs, nil
	}
	roots, err := s.shipRoots(ctx, goal, project, tasks)
	if err != nil {
		return nil, err
	}
	jobs := make([]shipJob, 0, len(roots))
	for _, r := range roots {
		jobs = append(jobs, shipJob{root: r.root, tip: r.tip})
	}
	return jobs, nil
}

func (s *Service) reach(ctx context.Context, goal domain.Goal, job shipJob, target domain.DeliveryStage, body string) (domain.Landing, string, error) {
	rootID := job.root.ID()
	step := land.Step{
		Current: job.landing, Branch: goal.LandingBranch(rootID), PullRequest: goal.PullRequestIn(rootID),
		Tip:     func(ctx context.Context) (domain.GitHash, error) { return s.tipOf(ctx, goal, job) },
		Request: task.LandRequest{Repository: job.root.Repository(), Branch: goal.LandingBranch(rootID), Base: job.root.Branch(), Title: goalTitle(goal), Body: body},
	}
	if issue := goal.Issue(); !issue.IsZero() {
		remote, err := s.git.Remote(ctx, job.root.Repository())
		if err != nil {
			return domain.Landing{}, "", fmt.Errorf("read the origin of the root %s: %w", rootID, err)
		}
		step.Request.Body = land.EndBody(body, issue.PullLine(remote))
	}
	return land.Ladder{Lander: s.lander, Pulls: s.pulls}.Reach(ctx, step, target)
}

func (s *Service) tipOf(ctx context.Context, goal domain.Goal, job shipJob) (domain.GitHash, error) {
	if job.tip != (domain.GitHash{}) {
		return job.tip, nil
	}
	dir, err := s.git.OpenGoalBranch(ctx, goal.Branch(), job.root.Repository(), goal.RootBaseOf(job.root.ID()))
	if err != nil {
		return domain.GitHash{}, fmt.Errorf("open the goal branch of the root %s: %w", job.root.ID(), err)
	}
	tip, err := s.git.Tip(ctx, dir, goal.Branch())
	if err != nil {
		return domain.GitHash{}, fmt.Errorf("read the goal tip of the root %s: %w", job.root.ID(), err)
	}
	return tip.Commit(), nil
}

type shipRoot struct {
	root domain.Root
	dir  string
	tip  domain.GitHash
}

func (r shipRoot) ofRoot(roots int) string {
	if roots < 2 {
		return ""
	}
	return " of the root " + r.root.ID().String()
}

func mergedInto(root domain.RootID, tasks []domain.Task) map[domain.TaskID]domain.GitHash {
	merged := map[domain.TaskID]domain.GitHash{}
	for _, t := range tasks {
		if t.State() != domain.TaskStateDone || !t.Kind().InRepository() {
			continue
		}
		for _, d := range t.Delivery().Roots() {
			if d.Root == root && d.Changed() && !d.InFolder() {
				merged[t.ID()] = d.Subject.Commit()
			}
		}
	}
	return merged
}

func (s *Service) shipRoots(ctx context.Context, goal domain.Goal, project domain.Project, tasks []domain.Task) ([]shipRoot, error) {
	var roots []shipRoot
	for _, root := range project.KnownRoots() {
		if len(mergedInto(root.ID(), tasks)) == 0 {
			continue
		}
		dir, err := s.git.OpenGoalBranch(ctx, goal.Branch(), root.Repository(), goal.RootBaseOf(root.ID()))
		if err != nil {
			return nil, fmt.Errorf("integrate: open the goal branch of the root %s: %w", root.ID(), err)
		}
		tip, err := s.git.Tip(ctx, dir, goal.Branch())
		if err != nil {
			return nil, fmt.Errorf("integrate: read the goal tip of the root %s: %w", root.ID(), err)
		}
		roots = append(roots, shipRoot{root: root, dir: dir, tip: tip.Commit()})
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("%w: no task of this goal merged work into a goal branch, so there is nothing to push", domain.ErrConflict)
	}
	for _, r := range roots {
		merged := mergedInto(r.root.ID(), tasks)
		if err := s.holdsEveryMergedTask(ctx, r, goal, merged, len(roots)); err != nil {
			return nil, err
		}
		if err := s.holdsOnlyEngineMerges(ctx, r, goal, merged, len(roots)); err != nil {
			return nil, err
		}
	}
	return roots, nil
}

func (s *Service) GoalChanges(ctx context.Context, goal domain.Goal) ([]domain.FileChange, error) {
	project, err := s.repo.GetProject(ctx, goal.ProjectID())
	if err != nil {
		return nil, err
	}
	several := len(project.KnownRoots()) > 1
	var changes []domain.FileChange
	for _, root := range project.KnownRoots() {
		if root.IsFolder() || goal.RootBaseOf(root.ID()) == (domain.GitHash{}) {
			continue
		}
		dir, err := s.git.OpenGoalBranch(ctx, goal.Branch(), root.Repository(), goal.RootBaseOf(root.ID()))
		if err != nil {
			return nil, fmt.Errorf("integrate: open the goal branch: %w", err)
		}
		tip, err := s.git.Tip(ctx, dir, goal.Branch())
		if err != nil {
			return nil, fmt.Errorf("integrate: read the goal tip: %w", err)
		}
		got, err := s.git.Changes(ctx, dir, goal.RootBaseOf(root.ID()), tip)
		if err != nil {
			return nil, err
		}
		for _, c := range got {
			if several {
				c.Path = root.ID().String() + "/" + c.Path
			}
			changes = append(changes, c)
		}
	}
	return changes, nil
}

func (s *Service) goalWork(ctx context.Context, goal domain.Goal) ([]domain.Task, map[domain.TaskID][]domain.Receipt, error) {
	var tasks []domain.Task
	receipts := map[domain.TaskID][]domain.Receipt{}
	for _, taskID := range goal.Tasks() {
		t, err := s.repo.GetTask(ctx, taskID)
		if err != nil {
			return nil, nil, err
		}
		got, err := s.repo.Receipts(ctx, taskID)
		if err != nil {
			return nil, nil, err
		}
		tasks = append(tasks, t)
		receipts[taskID] = got
	}
	return tasks, receipts, nil
}

func (s *Service) holdsEveryMergedTask(ctx context.Context, r shipRoot, goal domain.Goal, merged map[domain.TaskID]domain.GitHash, roots int) error {
	for _, id := range goal.Tasks() {
		commit, found := merged[id]
		if !found {
			continue
		}
		held, err := s.git.Contains(ctx, r.dir, goal.Branch(), commit)
		if err != nil {
			return fmt.Errorf("integrate: look for the work of task %s on the goal branch%s: %w", id, r.ofRoot(roots), err)
		}
		if !held {
			return fmt.Errorf("%w: the goal branch%s does not hold the merged work of task %s, nothing was pushed", domain.ErrConflict, r.ofRoot(roots), id)
		}
	}
	return nil
}

func (s *Service) holdsOnlyEngineMerges(ctx context.Context, r shipRoot, goal domain.Goal, merged map[domain.TaskID]domain.GitHash, roots int) error {
	chain, err := s.git.FirstParents(ctx, r.dir, goal.RootBaseOf(r.root.ID()), r.tip)
	if err != nil {
		return fmt.Errorf("integrate: read the commits of the goal branch%s: %w", r.ofRoot(roots), err)
	}
	for _, c := range chain {
		ours, err := s.engineMerge(ctx, r.dir, c, merged)
		if err != nil {
			return fmt.Errorf("integrate: read the commits of the goal branch%s: %w", r.ofRoot(roots), err)
		}
		if !ours {
			return fmt.Errorf("%w: the goal branch %s%s holds commit %s (%q), which is not a merge the app made of a task of this goal, so nothing was pushed. Take it off the goal branch and push again, or cancel the goal.", domain.ErrConflict, goal.Branch(), r.ofRoot(roots), c.Commit, domain.ClipRunes(domain.VisibleText(c.Subject), maxCommitSubjectRunes))
		}
	}
	return nil
}

func (s *Service) engineMerge(ctx context.Context, dir string, c ChainCommit, merged map[domain.TaskID]domain.GitHash) (bool, error) {
	named, _ := strings.CutPrefix(c.Subject, "Merge task ")
	id, _, _ := strings.Cut(named, ":")
	final, ok := merged[domain.TaskID(id)]
	switch {
	case len(c.Parents) != 2 || !ok:
		return false, nil
	case c.Parents[1] == final:
		return true, nil
	}
	return s.git.IsAncestor(ctx, dir, c.Parents[1], final)
}

func (s *Service) claimShip(id domain.GoalID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, taken := s.shipping[id]; taken {
		return false
	}
	s.shipping[id] = struct{}{}
	return true
}

func (s *Service) HoldShip(id domain.GoalID) (release func(), ok bool) {
	if !s.claimShip(id) {
		return nil, false
	}
	return func() { s.releaseShip(id) }, true
}

func (s *Service) releaseShip(id domain.GoalID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.shipping, id)
}

func goalTitle(g domain.Goal) string {
	first, _, _ := strings.Cut(strings.TrimSpace(g.Brief().String()), "\n")
	return domain.ClipAtWord(g.Issue().PublicLine(strings.TrimSpace(first)), maxTitleRunes)
}

func mergeMessage(g domain.Goal, t domain.Task) string {
	first, _, _ := strings.Cut(t.Contract().Title().String(), "\n")
	return domain.ClipRunes(fmt.Sprintf("Merge task %s: %s", t.ID(), g.Issue().PublicLine(strings.TrimSpace(first))), maxMessageRunes)
}

func conflictReport(a attempt, merge MergeResult) string {
	g, tip := a.goal, a.prev
	intro := fmt.Sprintf("Your task could not be merged into the goal branch %s%s: it changes the same lines as work of other tasks of this goal that was merged first.\n\nConflicting files:\n", g.Branch(), a.ofRoot())
	tail := fmt.Sprintf("\nWhat to do: the latest state of the goal%s is commit %s, and it is already in your repository. Run `git merge %s` on your branch%s, resolve every conflict so that both tasks' work survives, commit, and submit again.", a.ofRoot(), tip.Commit(), tip.Commit(), a.ofRoot())
	room := maxReportRunes - utf8.RuneCountInString(intro) - utf8.RuneCountInString(tail)
	files := fitFiles(merge.Conflicts, room)
	said := domain.ClipRunes("\nWhat git said:\n"+merge.Report, max(room-utf8.RuneCountInString(files), 0))
	return intro + files + said + tail
}

func fitFiles(paths []string, room int) string {
	var b strings.Builder
	used := 0
	for i, path := range paths {
		more := len(paths) - i
		line := "- " + path + "\n"
		summary := fmt.Sprintf("- and %d more\n", more)
		if i == maxListedFiles || used+utf8.RuneCountInString(line)+utf8.RuneCountInString(summary) > room && more > 1 {
			b.WriteString(domain.ClipRunes(summary, max(room-used, 0)))
			return b.String()
		}
		line = domain.ClipRunes(line, max(room-used, 0))
		b.WriteString(line)
		used += utf8.RuneCountInString(line)
	}
	return b.String()
}

func unrelatedReport(a attempt) string {
	return fmt.Sprintf("Your branch%s has no history in common with the goal branch %s, so it cannot be merged. The latest state of the goal is commit %s, and it is already in your repository. Run `git merge --allow-unrelated-histories %s` on your branch%s, resolve what conflicts, commit, and submit again.", a.ofRoot(), a.goal.Branch(), a.prev.Commit(), a.prev.Commit(), a.ofRoot())
}

func forkReport(a attempt) string {
	return fmt.Sprintf("Your branch%s meets the goal branch %s at a different commit than the one your review compared it against, so the diff they read is not the change the engine would merge. This happens when your branch holds merged work of other tasks in a way that hides a change, or when its history was rewritten. The engine moved your base to the latest state of the goal, commit %s, which is already in your repository. Run `git merge %s` on your branch%s (do not rebase), make sure no work of other tasks is removed or altered by accident, commit, and submit again.", a.ofRoot(), a.goal.Branch(), a.prev.Commit(), a.prev.Commit(), a.ofRoot())
}

func movedReport(a attempt) string {
	return fmt.Sprintf("Commits were added to your branch%s after the review approved commit %s. The engine merges only what was verified, so it merged nothing. Make sure your branch ends with the work you mean to deliver, commit it, and submit again so the review reads it.", a.ofRoot(), a.verified)
}

func storablePaths(paths []string) []string {
	var kept []string
	for _, path := range paths {
		if path != "" && utf8.RuneCountInString(path) <= maxStoredPathRunes && !strings.ContainsRune(path, 0) && len(kept) < maxStoredPaths {
			kept = append(kept, path)
		}
	}
	return kept
}
