package goal

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	defaultPollEvery = 2 * time.Second
	stopGrace        = 15 * time.Second
	cancelTries      = 5
)

var (
	ErrNoHost         = errors.New("goal: no persona has the role host")
	ErrGoalCancelled  = errors.New("goal: the goal was cancelled")
	ErrBaseUnreadable = errors.New("goal: the base branch of the project cannot be read")
	ErrPlanningOver   = errors.New("goal: this run planned a goal and that planning is over, so the run cannot be resumed")
)

type Settings struct {
	PollEvery time.Duration
	Logger    *slog.Logger
}

type hosting struct {
	cancel  context.CancelCauseFunc
	done    chan struct{}
	waiting string
}

type Service struct {
	store          Store
	runs           Runs
	repos          Repositories
	env            Environment
	tasks          Tasks
	kicker         Kicker
	afterPlanning  func()
	reasons        Waiter
	loads          Loads
	decisions      Decisions
	changes        Changes
	ships          Ships
	opener         task.Opener
	pulls          PullRequests
	issues         Issues
	asks           Asks
	afterApprove   func(ctx context.Context, a Approval) error
	afterAmendment func(ctx context.Context, o AmendmentOutcome)
	afterReadiness func(ctx context.Context, id domain.GoalID)
	settings       Settings
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	mu             sync.Mutex
	live           map[domain.RunID]*session
	hosts          map[domain.GoalID]*hosting
	woken          chan struct{}
	closed         bool
	lifecycle      sync.Mutex
	holdClock      Clock
	holdsChanged   chan struct{}
	holdsStarted   bool
	holdLoop       sync.WaitGroup
}

func New(store Store, runs Runs, repos Repositories, env Environment) *Service {
	ctx, cancel := context.WithCancel(context.Background())
	return &Service{
		store: store, runs: runs, repos: repos, env: env, ctx: ctx, cancel: cancel,
		live: map[domain.RunID]*session{}, hosts: map[domain.GoalID]*hosting{}, woken: make(chan struct{}),
		settings:  Settings{PollEvery: defaultPollEvery, Logger: slog.New(slog.DiscardHandler)},
		holdClock: env, holdsChanged: make(chan struct{}, 1),
	}
}

func (s *Service) WithSettings(settings Settings) *Service {
	s.settings = Settings{
		PollEvery: cmp.Or(settings.PollEvery, defaultPollEvery),
		Logger:    cmp.Or(settings.Logger, slog.New(slog.DiscardHandler)),
	}
	return s
}

func (s *Service) WithTasks(tasks Tasks) *Service {
	s.tasks = tasks
	return s
}

func (s *Service) WithScheduler(kicker Kicker) *Service {
	s.kicker = kicker
	return s
}

func (s *Service) AfterPlanning(then func()) *Service {
	s.afterPlanning = then
	return s
}

func (s *Service) WithLoads(loads Loads) *Service {
	s.loads = loads
	return s
}

func (s *Service) loadOf(ctx context.Context) []domain.RoleLoad {
	if s.loads == nil {
		return nil
	}
	return s.loads.Load(ctx)
}

func (s *Service) WithDecisions(d Decisions) *Service {
	s.decisions = d
	return s
}

const pastDecisionsWait = 5 * time.Second

func (s *Service) pastOf(ctx context.Context, g domain.Goal) []PastDecision {
	if s.decisions == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, pastDecisionsWait)
	defer cancel()
	past, err := s.decisions.PastDecisions(ctx, g.ProjectID(), maxPastDecisions)
	if err != nil {
		s.settings.Logger.Warn("goal: the past decisions could not be read, planning without them", "goal", g.ID().String(), "error", err)
		return nil
	}
	return past
}

func (s *Service) WithWaiting(waiter Waiter) *Service {
	s.reasons = waiter
	return s
}

func (s *Service) WithChanges(changes Changes) *Service {
	s.changes = changes
	return s
}

func (s *Service) WithShips(ships Ships) *Service {
	s.ships = ships
	return s
}

func (s *Service) WithAsks(asks Asks) *Service {
	s.asks = asks
	return s
}

func (s *Service) AsksChanged() { s.wake() }

func (s *Service) WithOpener(opener task.Opener) *Service {
	s.opener = opener
	return s
}

func (s *Service) WithPullRequests(pulls PullRequests) *Service {
	s.pulls = pulls
	return s
}

func (s *Service) WithIssues(issues Issues) *Service {
	s.issues = issues
	return s
}

func (s *Service) AfterApprove(observe func(ctx context.Context, a Approval) error) *Service {
	s.afterApprove = observe
	return s
}

func (s *Service) OpenLink(ctx context.Context, id, root, link string) error {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return err
	}
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return err
	}
	rootID, err := domain.ParseRootID(root)
	if err != nil {
		return err
	}
	landing := domain.LandingIn(g.Landings(), rootID)
	var address string
	switch link {
	case "pull_request":
		address = landing.PullRequest()
	case "compare":
		address = landing.Compare()
	default:
		return fmt.Errorf("%w: link is not pull_request or compare", domain.ErrInvalid)
	}
	if address == "" {
		return fmt.Errorf("%w: this goal has no %s address in the root %s", domain.ErrConflict, link, rootID)
	}
	if s.opener == nil {
		return fmt.Errorf("%w: this engine cannot open a browser", domain.ErrConflict)
	}
	return s.opener.Open(ctx, address)
}

func (s *Service) Get(ctx context.Context, id string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	return s.view(ctx, g)
}

func (s *Service) Submit(ctx context.Context, projectID, brief string) (GoalView, error) {
	pid, err := domain.ParseProjectID(projectID)
	if err != nil {
		return GoalView{}, err
	}
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return GoalView{}, err
	}
	project, err := s.store.GetProject(ctx, pid)
	if err != nil {
		return GoalView{}, err
	}
	return s.submitIn(ctx, project, parsed, origin{})
}

type origin struct {
	id       domain.GoalID
	target   domain.PullTarget
	head     domain.GitHash
	logs     domain.CheckLogs
	issue    domain.IssueRef
	schedule domain.ScheduleID
}

func (s *Service) submitIn(ctx context.Context, project domain.Project, brief domain.Brief, from origin) (GoalView, error) {
	var rootBases []domain.RootCommit
	for _, root := range project.Roots() {
		if root.IsFolder() {
			continue
		}
		base := from.head
		if from.target.IsZero() || root.ID() != from.target.Root() {
			var err error
			if base, err = s.repos.BaseCommit(ctx, root.Repository(), root.Branch()); err != nil {
				return GoalView{}, fmt.Errorf("%w: %s in %s (%v). Check that the branch exists in the repository, then submit again", ErrBaseUnreadable, root.Branch(), root.Repository(), err)
			}
		}
		rootBases = append(rootBases, domain.RootCommit{Root: root.ID(), Commit: base})
	}
	id, err := from.goalID(s.env.NewID)
	if err != nil {
		return GoalView{}, err
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		return GoalView{}, err
	}
	taken := make([]domain.Branch, 0, len(board.Goals))
	for _, other := range board.Goals {
		taken = append(taken, other.Branch())
	}
	var submitted domain.Goal
	var events []domain.Event
	switch at := s.env.Now(); {
	case !from.target.IsZero():
		if submitted, events, err = domain.SubmitGoalOnPullRequest(id, project.ID(), brief, rootBases, from.target, at, taken); err != nil {
			return GoalView{}, err
		}
	case !from.issue.IsZero():
		submitted, events = domain.SubmitGoalFromIssue(id, project.ID(), brief, rootBases, from.issue, at, taken)
	case from.schedule != "":
		submitted, events = domain.SubmitScheduledGoal(id, project.ID(), brief, rootBases, from.schedule, at, taken)
	default:
		submitted, events = domain.SubmitGoalAvoiding(id, project.ID(), brief, rootBases, at, taken)
	}
	saved, err := s.saveAndQueue(ctx, submitted.WithCheckLogs(from.logs), events)
	if err != nil {
		return GoalView{}, err
	}
	view, err := s.view(ctx, saved)
	view.Existing = saved.ID() != submitted.ID()
	return view, err
}

func (s *Service) saveAndQueue(ctx context.Context, submitted domain.Goal, events []domain.Event) (domain.Goal, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if !submitted.Issue().IsZero() {
		board, err := s.store.Board(ctx)
		if err != nil {
			return domain.Goal{}, err
		}
		if existing, ok := unfinishedOn(board.Goals, submitted.Issue()); ok {
			return existing, nil
		}
	}
	if err := s.store.SaveGoal(ctx, submitted, events...); err != nil {
		return domain.Goal{}, err
	}
	s.queue(submitted.ID())
	return submitted, nil
}

func (s *Service) WhileNotPlanning(ctx context.Context, do func() error) (bool, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	board, err := s.store.Board(ctx)
	if err != nil {
		return false, err
	}
	for _, g := range board.Goals {
		if g.HostPlans() || g.Held() || s.planning(g.ID()) {
			return false, nil
		}
	}
	return true, do()
}

func (s *Service) SendBack(ctx context.Context, id, note string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	sent, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.SendBack(note, s.env.Now())
	})
	if err != nil {
		return GoalView{}, err
	}
	s.queue(goalID)
	return s.view(ctx, sent)
}

func (s *Service) Replan(ctx context.Context, id string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	if g.State() != domain.GoalStatePlanning {
		return GoalView{}, fmt.Errorf("%w: a %s goal has nothing to plan", domain.ErrConflict, g.State())
	}
	if s.planning(goalID) && !g.Answered() {
		return GoalView{}, fmt.Errorf("%w: the host is already planning this goal", domain.ErrConflict)
	}
	replanned, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Replan(s.env.Now()) })
	if err != nil {
		return GoalView{}, err
	}
	s.queue(goalID)
	return s.view(ctx, replanned)
}

type ApproveInput struct {
	GoalID  string
	Reviews map[string]string
}

func (s *Service) Approve(ctx context.Context, id string) (GoalView, error) {
	return s.ApproveWith(ctx, ApproveInput{GoalID: id})
}

func (s *Service) ApproveWith(ctx context.Context, in ApproveInput) (GoalView, error) {
	view, approval, err := s.approve(ctx, in)
	if err == nil && !approval.At.IsZero() {
		s.announce(ctx, approval)
	}
	return view, err
}

func (s *Service) announce(ctx context.Context, a Approval) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.afterApprove == nil {
		return
	}
	s.wg.Go(func() { s.announceApproval(ctx, a) })
}

func (s *Service) approve(ctx context.Context, in ApproveInput) (GoalView, Approval, error) {
	goalID, err := domain.ParseGoalID(in.GoalID)
	if err != nil {
		return GoalView{}, Approval{}, err
	}
	reviews, err := ownersReviews(in.Reviews)
	if err != nil {
		return GoalView{}, Approval{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, Approval{}, err
	}
	if len(g.Tasks()) > 0 && g.State() != domain.GoalStateCancelled {
		view, err := s.view(ctx, g)
		return view, Approval{}, err
	}
	ids, err := s.createTasks(ctx, g, reviews)
	if err != nil {
		return GoalView{}, Approval{}, err
	}
	at := s.env.Now()
	approved, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Approve(ids, at)
	})
	if err != nil {
		return GoalView{}, Approval{}, err
	}
	approval, err := s.started(ctx, approved, at)
	return approval.Goal, approval, err
}

func (s *Service) announceApproval(ctx context.Context, a Approval) {
	ctx = context.WithoutCancel(ctx)
	host, err := s.host(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: an approved plan was not announced, the next start announces it", "goal", a.Goal.ID, "error", err)
		return
	}
	a.Host = host
	if err := s.afterApprove(ctx, a); err != nil {
		s.settings.Logger.Warn("goal: the observer of an approved plan failed, the next start retries it", "goal", a.Goal.ID, "error", err)
	}
}

func ownersReviews(in map[string]string) (map[domain.PlanKey]domain.ReviewChoice, error) {
	reviews := make(map[domain.PlanKey]domain.ReviewChoice, len(in))
	for key, level := range in {
		choice, err := domain.ParseReviewChoice(domain.ReviewChoiceInput{Level: level}, domain.ChosenByOwner)
		if err != nil {
			return nil, fmt.Errorf("%w: the review of %q must be none, light or full", domain.ErrInvalid, key)
		}
		reviews[domain.PlanKey(key)] = choice
	}
	return reviews, nil
}

func (s *Service) createTasks(ctx context.Context, g domain.Goal, reviews map[domain.PlanKey]domain.ReviewChoice) ([]domain.TaskID, error) {
	if g.State() != domain.GoalStateProposed {
		return nil, fmt.Errorf("%w: a %s goal cannot be approved", domain.ErrConflict, g.State())
	}
	plan := g.Plan()
	items := plan.Items()
	for _, item := range items {
		if !item.RoleFitsKind() {
			return nil, fmt.Errorf("%w: the stored plan gives the %s task %q to the %s role, so no task was made; send the plan back", domain.ErrInvalid, item.Kind(), item.Key(), item.Role())
		}
	}
	for key := range reviews {
		if !slices.ContainsFunc(items, func(item domain.PlanItem) bool { return item.Key() == key }) {
			return nil, fmt.Errorf("%w: the plan has no task %q to set a review for", domain.ErrInvalid, key)
		}
	}
	byKey := make(map[domain.PlanKey]domain.PlanItem, len(items))
	ids := make([]domain.TaskID, len(items))
	idOf := make(map[domain.PlanKey]domain.TaskID, len(items))
	for i, item := range items {
		byKey[item.Key()] = item
		ids[i] = taskIDFor(g.ID(), plan, item.Key())
		idOf[item.Key()] = ids[i]
	}
	for _, key := range plan.Order() {
		item := byKey[key]
		review := item.Review()
		if owners, set := reviews[key]; set {
			review = owners.WithConsults(review.Consults())
		}
		if err := s.createTask(ctx, g, item, review, idOf); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (s *Service) createTask(ctx context.Context, g domain.Goal, item domain.PlanItem, review domain.ReviewChoice, idOf map[domain.PlanKey]domain.TaskID) error {
	id := idOf[item.Key()]
	if _, err := s.store.GetTask(ctx, id); err == nil {
		return nil
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	deps := make([]domain.TaskID, 0, len(item.DependsOn()))
	for _, dep := range item.DependsOn() {
		deps = append(deps, idOf[dep])
	}
	created, events, err := domain.CreatePlannedTask(id, g.ProjectID(), g.ID(), deps, item, review, s.env.Now())
	if err != nil {
		return err
	}
	return s.store.SaveTask(ctx, created, events...)
}

func (s *Service) Cancel(ctx context.Context, id string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.ships != nil {
		release, ok := s.ships.HoldShip(goalID)
		if !ok {
			return GoalView{}, fmt.Errorf("%w: this goal is being pushed right now, wait for the push to finish and cancel it after", domain.ErrConflict)
		}
		defer release()
	}
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	if g.State() != domain.GoalStateCancelled {
		if g, err = s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(s.env.Now()) }); err != nil {
			return GoalView{}, err
		}
	}
	s.stopPlanning(goalID)
	if err := s.sweep(ctx, g); err != nil {
		return GoalView{}, err
	}
	s.freed()
	return s.view(ctx, g)
}

func (s *Service) sweep(ctx context.Context, g domain.Goal) error {
	orphans, err := s.orphansOf(ctx, g)
	if err != nil {
		return err
	}
	return s.cancelAll(ctx, append(g.Tasks(), orphans...))
}

func (s *Service) sweepOrphans(ctx context.Context, g domain.Goal) error {
	orphans, err := s.orphansOf(ctx, g)
	if err != nil {
		return err
	}
	return s.cancelAll(ctx, orphans)
}

func (s *Service) orphansOf(ctx context.Context, g domain.Goal) ([]domain.TaskID, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return nil, err
	}
	members := g.Tasks()
	var orphans []domain.TaskID
	for _, t := range board.Tasks {
		if t.GoalID() == g.ID() && !t.State().Terminal() && !slices.Contains(members, t.ID()) {
			orphans = append(orphans, t.ID())
		}
	}
	return orphans, nil
}

func (s *Service) cancelAll(ctx context.Context, ids []domain.TaskID) error {
	if len(ids) == 0 {
		return nil
	}
	if s.tasks == nil {
		return errors.New("goal: the tasks of a cancelled goal cannot be stopped, no task service is wired")
	}
	var errs []error
	for _, id := range ids {
		errs = append(errs, s.cancelTask(ctx, id))
	}
	return errors.Join(errs...)
}

func (s *Service) cancelTask(ctx context.Context, id domain.TaskID) error {
	for range cancelTries {
		t, err := s.store.GetTask(ctx, id)
		if err != nil {
			return err
		}
		if t.State().Terminal() {
			return nil
		}
		if t.State() == domain.TaskStateActive {
			if _, err := s.tasks.Stop(ctx, id.String()); err != nil && !errors.Is(err, domain.ErrConflict) {
				return fmt.Errorf("goal: stop the run of task %s: %w", id, err)
			}
		}
		_, err = s.tasks.Cancel(ctx, id.String())
		if err == nil {
			return nil
		}
		if !errors.Is(err, domain.ErrConflict) {
			return fmt.Errorf("goal: cancel task %s: %w", id, err)
		}
	}
	return fmt.Errorf("goal: task %s kept changing state while it was being cancelled, cancel the goal again", id)
}

func (s *Service) Recover(ctx context.Context) error {
	board, err := s.store.Board(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, g := range board.Goals {
		switch g.State() {
		case domain.GoalStatePlanning:
			if g.HostPlans() {
				s.queue(g.ID())
			}
		case domain.GoalStateCancelled:
			errs = append(errs, s.sweep(ctx, g))
		case domain.GoalStateRunning, domain.GoalStateReadyToShip:
			errs = append(errs, s.sweepOrphans(ctx, g), s.sweepDropped(ctx, g))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) Drain() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.holdLoop.Wait()
	s.wg.Wait()
}

func (s *Service) Wait() { s.wg.Wait() }
