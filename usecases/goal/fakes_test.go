package goal_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

var at = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

const projectUID = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

type counterEnv struct {
	mu      sync.Mutex
	n       int
	reads   int
	ticking bool
	clock   *fakeclock.Clock
}

func (e *counterEnv) Now() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.ticking {
		return at
	}
	e.reads++
	return at.Add(time.Duration(e.reads) * time.Second)
}

func (e *counterEnv) After(d time.Duration) <-chan time.Time { return e.clock.After(d) }

func (e *counterEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

func hash(n int) domain.GitHash {
	h, err := domain.ParseGitHash(fmt.Sprintf("%040x", n))
	if err != nil {
		panic(err)
	}
	return h
}

func persona(id string, role domain.Role) domain.Persona {
	name, _ := domain.ParseName(id)
	return domain.NewPersona(domain.PersonaID(id), name, role)
}

type flakyStore struct {
	*memory.Store
	mu        sync.Mutex
	saves     int
	failAfter int
	holdSave  chan struct{}
	holding   chan struct{}

	goalReadFailures   int
	goalUpdateFailures int
	pauses             map[string]pause
}

type pause struct {
	reached chan struct{}
	resume  chan struct{}
}

func (s *flakyStore) pauseNext(call string) (reached <-chan struct{}, resume chan<- struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := pause{reached: make(chan struct{}), resume: make(chan struct{})}
	if s.pauses == nil {
		s.pauses = map[string]pause{}
	}
	s.pauses[call] = p
	return p.reached, p.resume
}

func (s *flakyStore) pauseAt(call string) {
	s.mu.Lock()
	p, ok := s.pauses[call]
	delete(s.pauses, call)
	s.mu.Unlock()
	if ok {
		close(p.reached)
		<-p.resume
	}
}

func (s *flakyStore) Board(ctx context.Context) (task.Snapshot, error) {
	board, err := s.Store.Board(ctx)
	s.pauseAt("Board")
	return board, err
}

func (s *flakyStore) SaveProject(ctx context.Context, p domain.Project, events ...domain.Event) error {
	s.pauseAt("SaveProject")
	return s.Store.SaveProject(ctx, p, events...)
}

func (s *flakyStore) UpdateProject(ctx context.Context, id domain.ProjectID, change func(domain.Project) (domain.Project, []domain.Event, error)) (domain.Project, error) {
	s.pauseAt("UpdateProject")
	return s.Store.UpdateProject(ctx, id, change)
}

func (s *flakyStore) SaveTask(ctx context.Context, t domain.Task, events ...domain.Event) error {
	s.mu.Lock()
	s.saves++
	broken := s.failAfter > 0 && s.saves > s.failAfter
	hold, holding := s.holdSave, s.holding
	s.mu.Unlock()
	if hold != nil {
		select {
		case holding <- struct{}{}:
		default:
		}
		<-hold
	}
	if broken {
		return errors.New("the disk went away")
	}
	return s.Store.SaveTask(ctx, t, events...)
}

func (s *flakyStore) Snapshot(ctx context.Context) (roster.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return roster.Snapshot{}, err
	}
	return s.Store.Snapshot(ctx)
}

func (s *flakyStore) failGoalReads(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.goalReadFailures = n
}

func (s *flakyStore) failGoalUpdates(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.goalUpdateFailures = n
}

func (s *flakyStore) GetGoal(ctx context.Context, id domain.GoalID) (domain.Goal, error) {
	s.mu.Lock()
	fail := s.goalReadFailures > 0
	if fail {
		s.goalReadFailures--
	}
	s.mu.Unlock()
	if fail {
		return domain.Goal{}, errors.New("the disk is busy")
	}
	return s.Store.GetGoal(ctx, id)
}

func (s *flakyStore) UpdateGoal(ctx context.Context, id domain.GoalID, change func(domain.Goal) (domain.Goal, []domain.Event, error)) (domain.Goal, error) {
	s.mu.Lock()
	fail := s.goalUpdateFailures > 0
	if fail {
		s.goalUpdateFailures--
	}
	s.mu.Unlock()
	if fail {
		return domain.Goal{}, errors.New("the disk is busy")
	}
	return s.Store.UpdateGoal(ctx, id, change)
}

func (s *flakyStore) heal() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failAfter = 0
}

type fakeClones struct {
	mu      sync.Mutex
	base    domain.GitHash
	summary goal.RepoSummary
	failure error
	asked   []domain.GitHash
	remote  string
}

func (c *fakeClones) Remote(context.Context, domain.Repository) (string, error) {
	return c.remote, nil
}

func (c *fakeClones) BaseCommit(context.Context, domain.Repository, domain.Branch) (domain.GitHash, error) {
	return c.base, nil
}

func (c *fakeClones) Summary(_ context.Context, _ domain.Project, commit domain.GitHash) (goal.RepoSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.asked = append(c.asked, commit)
	return c.summary, c.failure
}

type fakeRuns struct {
	mu       sync.Mutex
	busy     map[domain.PersonaID]bool
	blocked  error
	startErr error
	started  []goal.StartRun
	stopped  []domain.RunID
	closed   []domain.RunID
	script   func(req goal.StartRun)
	reopened run.TaskRun
	hosts    map[domain.RunID]bool
	canCalls int
	stopping chan struct{}
}

func newFakeRuns() *fakeRuns {
	return &fakeRuns{busy: map[domain.PersonaID]bool{}, hosts: map[domain.RunID]bool{}}
}

func (f *fakeRuns) callsToCanStart() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.canCalls
}

func (f *fakeRuns) CanStart(_ context.Context, p domain.PersonaID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.canCalls++
	switch {
	case f.blocked != nil:
		return f.blocked
	case f.busy[p]:
		return fmt.Errorf("%w: %w: %s already has a live run", run.ErrPersonaBusy, run.ErrRunBusy, p)
	}
	return nil
}

func (f *fakeRuns) Start(_ context.Context, req goal.StartRun) error {
	f.mu.Lock()
	if f.startErr != nil {
		defer f.mu.Unlock()
		return f.startErr
	}
	f.busy[req.Persona] = true
	f.started = append(f.started, req)
	script := f.script
	f.mu.Unlock()
	if script != nil {
		go script(req)
	}
	return nil
}

func (f *fakeRuns) Reopen(_ context.Context, _ domain.RunID, _ goal.Agent, inPlace bool) (run.TaskRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reopened := f.reopened
	reopened.InPlace = inPlace
	return reopened, nil
}

func (f *fakeRuns) Stop(_ context.Context, id domain.RunID) error {
	if f.stopping != nil {
		<-f.stopping
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = append(f.stopped, id)
	for _, req := range f.started {
		if req.RunID == id {
			delete(f.busy, req.Persona)
		}
	}
	return nil
}

func (f *fakeRuns) Close(id domain.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, id)
}

func (f *fakeRuns) IsHost(_ context.Context, id domain.RunID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.hosts[id], nil
}

func (f *fakeRuns) snapshot() (started []goal.StartRun, stopped, closed []domain.RunID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]goal.StartRun(nil), f.started...), append([]domain.RunID(nil), f.stopped...), append([]domain.RunID(nil), f.closed...)
}

type fakeTasks struct {
	mu        sync.Mutex
	store     *memory.Store
	stopped   []string
	cancelled []string
	failOn    map[string]error
	conflicts map[string]int
}

func (f *fakeTasks) Stop(ctx context.Context, id string) (task.TaskView, error) {
	f.mu.Lock()
	f.stopped = append(f.stopped, id)
	f.mu.Unlock()
	taskID, _ := domain.ParseTaskID(id)
	_, err := f.store.UpdateTask(ctx, taskID, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Release(t.Run(), domain.ReleaseRunStopped, at)
	})
	return task.TaskView{ID: id}, err
}

func (f *fakeTasks) Cancel(ctx context.Context, id string) (task.TaskView, error) {
	f.mu.Lock()
	failure := f.failOn[id]
	f.cancelled = append(f.cancelled, id)
	if f.conflicts[id] > 0 {
		f.conflicts[id]--
		failure = fmt.Errorf("%w: the task moved", domain.ErrConflict)
	}
	f.mu.Unlock()
	if failure != nil {
		return task.TaskView{}, failure
	}
	taskID, _ := domain.ParseTaskID(id)
	_, err := f.store.UpdateTask(ctx, taskID, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Cancel(at) })
	return task.TaskView{ID: id}, err
}

func (f *fakeTasks) calls() (stopped, cancelled []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.stopped...), append([]string(nil), f.cancelled...)
}

type fakeKicker struct {
	mu    sync.Mutex
	kicks int
}

func (k *fakeKicker) Kick() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kicks++
}

func (k *fakeKicker) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kicks
}

type rig struct {
	svc     *goal.Service
	store   *flakyStore
	clones  *fakeClones
	runs    *fakeRuns
	tasks   *fakeTasks
	kicker  *fakeKicker
	project domain.Project
	clock   *fakeclock.Clock
}

func newRig(t *testing.T, personas ...domain.Persona) *rig {
	t.Helper()
	return newRigOn(t, &counterEnv{}, personas...)
}

func newRigOn(t *testing.T, env *counterEnv, personas ...domain.Persona) *rig {
	t.Helper()
	if len(personas) == 0 {
		personas = []domain.Persona{persona("erlich", domain.RoleHost), persona("dinesh", domain.RoleBuilder)}
	}
	memStore := memory.NewStore()
	for _, p := range personas {
		require.NoError(t, memStore.Save(t.Context(), p, p.Created(at)))
	}
	name, _ := domain.ParseName("Demo")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID(projectUID)
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, memStore.SaveProject(t.Context(), project, events...))
	r := &rig{
		store: &flakyStore{Store: memStore}, clones: &fakeClones{base: hash(7), remote: "git@github.com:o/r.git", summary: goal.RepoSummary{Tree: []string{"README.md", "cmd/", "cmd/main.go"}, Readme: "# Demo\n"}},
		runs: newFakeRuns(), tasks: &fakeTasks{store: memStore, failOn: map[string]error{}, conflicts: map[string]int{}}, kicker: &fakeKicker{}, project: project, clock: fakeclock.New(at),
	}
	env.clock = r.clock
	r.svc = goal.New(r.store, r.runs, r.clones, env).WithTasks(r.tasks).WithScheduler(r.kicker).
		WithSettings(goal.Settings{PollEvery: 5 * time.Millisecond})
	t.Cleanup(r.svc.Drain)
	return r
}

func validPlan() domain.PlanInput {
	item := func(key string, size string, deps ...string) domain.PlanItemInput {
		return domain.PlanItemInput{
			Key: key, Role: "builder", Size: size, DependsOn: deps,
			Contract: domain.ContractInput{Title: "Task " + key, Objective: "do " + key, Criteria: []string{key + " works"}},
			Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		}
	}
	return domain.PlanInput{Rationale: "three parts", Items: []domain.PlanItemInput{item("a", "S"), item("b", "M"), item("c", "S", "a", "b")}}
}

func cyclicPlan() domain.PlanInput {
	plan := validPlan()
	plan.Items[0].DependsOn = []string{"c"}
	return plan
}

func (r *rig) proposes(plans ...domain.PlanInput) {
	r.runs.script = func(req goal.StartRun) {
		for _, plan := range plans {
			if _, err := req.Agent.Propose(context.Background(), req.RunID, plan); err == nil {
				return
			}
		}
	}
}

func (r *rig) goalState(t *testing.T, id string) domain.Goal {
	t.Helper()
	goalID, err := domain.ParseGoalID(id)
	require.NoError(t, err)
	g, err := r.store.Store.GetGoal(t.Context(), goalID)
	require.NoError(t, err)
	return g
}

func (r *rig) awaitGoal(t *testing.T, id string, state domain.GoalState) domain.Goal {
	t.Helper()
	eventually.Until(t, func() bool { return r.goalState(t, id).State() == state }, 5*time.Second, 5*time.Millisecond, "the goal should be %s, it is %s", state, r.goalState(t, id).State())
	return r.goalState(t, id)
}

func (r *rig) pumpUntilProblem(t *testing.T, id string, step time.Duration) domain.Goal {
	t.Helper()
	r.clock.Pump(t, func() bool { return r.goalState(t, id).Problem() != "" }, step, nil)
	return r.goalState(t, id)
}

func (r *rig) pumpFor(t *testing.T, ticks int, step time.Duration) {
	t.Helper()
	elapsed := 0
	r.clock.Pump(t, func() bool { return elapsed >= ticks }, step, func(int) { elapsed++ })
}

func (r *rig) awaitProblem(t *testing.T, id string) domain.Goal {
	t.Helper()
	eventually.Until(t, func() bool { return r.goalState(t, id).Problem() != "" }, 5*time.Second, 5*time.Millisecond, "the goal should record a planning failure")
	return r.goalState(t, id)
}

func (r *rig) submit(t *testing.T) goal.GoalView {
	t.Helper()
	view, err := r.svc.Submit(t.Context(), projectUID, "Add a /version endpoint with a test")
	require.NoError(t, err)
	return view
}

func (r *rig) proposed(t *testing.T) goal.GoalView {
	t.Helper()
	r.proposes(validPlan())
	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()
	return view
}
