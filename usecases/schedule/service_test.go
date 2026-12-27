package schedule_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	commit = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	tree   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
)

func uid(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

type clock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []waiter
}

type waiter struct {
	at time.Time
	ch chan time.Time
}

func newClock() *clock { return &clock{now: time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch := make(chan time.Time, 1)
	c.waiters = append(c.waiters, waiter{at: c.now.Add(d), ch: ch})
	return ch
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	kept := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(c.now) {
			kept = append(kept, w)
			continue
		}
		w.ch <- c.now
	}
	c.waiters = kept
}

func (c *clock) pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.waiters)
}

type countingReader struct {
	*memory.Store
	boards atomic.Int64
}

func (r *countingReader) Board(ctx context.Context) (task.Snapshot, error) {
	r.boards.Add(1)
	return r.Store.Board(ctx)
}

type fakeRuns struct {
	mu         sync.Mutex
	live       run.LiveView
	paused     bool
	unusable   string
	stoppedIDs []domain.RunID
	stoppedErr error
}

func (r *fakeRuns) Stopped(context.Context) ([]domain.RunID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.stoppedIDs), r.stoppedErr
}

func (r *fakeRuns) Live() run.LiveView {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.live
}

func (r *fakeRuns) Lane() run.LaneView {
	r.mu.Lock()
	defer r.mu.Unlock()
	return run.LaneView{Paused: r.paused}
}

func (r *fakeRuns) RuntimeRefusal() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unusable
}

func (r *fakeRuns) set(f func(*fakeRuns)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f(r)
}

type call struct{ task, persona string }

type fakeStarter struct {
	mu         sync.Mutex
	calls      []call
	resumes    []string
	resumeErrs map[string]error
	errs       map[string]error
	gate       chan struct{}
	entered    chan struct{}
	ctxErrs    []error
	store      *memory.Store
}

func (f *fakeStarter) Start(ctx context.Context, in work.StartInput) (task.TaskView, error) {
	f.mu.Lock()
	f.calls = append(f.calls, call{in.TaskID, in.PersonaID})
	err, gate, entered := f.errs[in.TaskID], f.gate, f.entered
	f.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			f.mu.Lock()
			f.ctxErrs = append(f.ctxErrs, ctx.Err())
			f.mu.Unlock()
			return task.TaskView{}, ctx.Err()
		}
	}
	if err != nil {
		return task.TaskView{}, err
	}
	if f.store != nil {
		id, _ := domain.ParseTaskID(in.TaskID)
		pin, _ := domain.ParseGitHash(commit)
		_, err := f.store.UpdateTask(ctx, id, func(t domain.Task) (domain.Task, []domain.Event, error) {
			return t.Start(domain.PersonaID(in.PersonaID), domain.RunID(uid(900)), domain.NewPin([]domain.RootCommit{{Root: "demo", Commit: pin}}), time.Now())
		})
		return task.TaskView{}, err
	}
	return task.TaskView{}, nil
}

func (f *fakeStarter) Resume(_ context.Context, taskID string) (task.TaskView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumes = append(f.resumes, taskID)
	return task.TaskView{}, f.resumeErrs[taskID]
}

func (f *fakeStarter) resumed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.resumes)
}

func (f *fakeStarter) failResume(taskID string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resumeErrs[taskID] = err
}

func (f *fakeStarter) started() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *fakeStarter) fail(taskID string, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.errs[taskID] = err
}

type rig struct {
	t       *testing.T
	store   *countingReader
	runs    *fakeRuns
	starter *fakeStarter
	clock   *clock
	svc     *schedule.Service
	goal    domain.GoalID
	project domain.ProjectID
	next    int
	members map[domain.GoalID][]domain.TaskID
}

func newRig(t *testing.T) *rig {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	r := &rig{t: t, store: &countingReader{Store: store}, runs: &fakeRuns{live: run.LiveView{Limit: 4}}, starter: &fakeStarter{errs: map[string]error{}, resumeErrs: map[string]error{}}, clock: newClock(), next: 1}
	r.svc = schedule.New(r.store, r.runs, r.starter, r.clock).WithMaxAttempts(3)
	t.Cleanup(r.svc.Drain)
	name, _ := domain.ParseName("Demo")
	repository, _ := domain.ParseRepository("/tmp/demo")
	branch, _ := domain.ParseBranch("main")
	r.project = domain.ProjectID(uid(500))
	project, events := domain.AddProject(r.project, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), r.clock.Now())
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	r.goal = r.runningGoal(uid(600))
	return r
}

func (r *rig) runningGoal(goalID string) domain.GoalID {
	r.t.Helper()
	id := domain.GoalID(goalID)
	root, _ := domain.ParseGitHash(commit)
	brief, _ := domain.ParseBrief("Do the thing")
	submitted, events := domain.SubmitGoal(id, r.project, brief, []domain.RootCommit{{Root: "demo", Commit: root}}, r.clock.Now())
	require.NoError(r.t, r.store.SaveGoal(r.t.Context(), submitted, events...))
	r.members = map[domain.GoalID][]domain.TaskID{}
	r.setMembers(id, nil)
	return id
}

func (r *rig) setMembers(goal domain.GoalID, members []domain.TaskID) {
	r.t.Helper()
	r.members[goal] = members
	current, err := r.store.GetGoal(r.t.Context(), goal)
	require.NoError(r.t, err)
	snapshot := current.Snapshot()
	snapshot.State = domain.GoalStateRunning
	snapshot.Plan = domain.PlanInput{Rationale: "plan"}
	for i := range max(len(members), 1) {
		snapshot.Plan.Items = append(snapshot.Plan.Items, domain.PlanItemInput{
			Key: fmt.Sprintf("t%d", i+1), Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "t", Objective: "x", Criteria: []string{"y"}},
			Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
		})
	}
	snapshot.Tasks = slices.Clone(members)
	if len(members) == 0 {
		snapshot.Tasks = []domain.TaskID{domain.TaskID(uid(700))}
	}
	restored, err := domain.RestoreGoal(snapshot)
	require.NoError(r.t, err)
	require.NoError(r.t, r.store.SaveGoal(r.t.Context(), restored))
}

func (r *rig) goalTask(title string, deps ...domain.TaskID) domain.TaskID {
	r.t.Helper()
	id := domain.TaskID(uid(r.next))
	r.next++
	contract, err := domain.ParseContract(domain.ContractInput{Title: title, Objective: "x", Criteria: []string{"y"}})
	require.NoError(r.t, err)
	created, _, err := domain.CreateGoalTask(id, r.project, r.goal, deps, "", domain.KindCode, domain.SizeS, 0, contract, r.clock.Now())
	require.NoError(r.t, err)
	require.NoError(r.t, r.store.SaveTask(r.t.Context(), created))
	r.setMembers(r.goal, append(slices.Clone(r.members[r.goal]), id))
	return id
}

func (r *rig) standaloneTask(title string) domain.TaskID {
	r.t.Helper()
	id := domain.TaskID(uid(r.next))
	r.next++
	contract, err := domain.ParseContract(domain.ContractInput{Title: title, Objective: "x", Criteria: []string{"y"}})
	require.NoError(r.t, err)
	created, events := domain.CreateTask(id, r.project, contract, r.clock.Now())
	require.NoError(r.t, r.store.SaveTask(r.t.Context(), created, events...))
	_, err = r.store.UpdateTask(r.t.Context(), id, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.MakeReady(r.clock.Now()) })
	require.NoError(r.t, err)
	return id
}

func (r *rig) update(id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) {
	r.t.Helper()
	_, err := r.store.UpdateTask(r.t.Context(), id, change)
	require.NoError(r.t, err)
}

func (r *rig) activate(id domain.TaskID, persona string) {
	r.t.Helper()
	base, _ := domain.ParseGitHash(commit)
	r.update(id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Start(domain.PersonaID(persona), domain.RunID(uid(800+r.next)), domain.NewPin([]domain.RootCommit{{Root: "demo", Commit: base}}), r.clock.Now())
	})
}

func (r *rig) release(id domain.TaskID) {
	r.t.Helper()
	current, err := r.store.GetTask(r.t.Context(), id)
	require.NoError(r.t, err)
	r.update(id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Release(current.Run(), domain.ReleaseRunFailed, r.clock.Now())
	})
}

func (r *rig) submit(id domain.TaskID) {
	r.t.Helper()
	current, err := r.store.GetTask(r.t.Context(), id)
	require.NoError(r.t, err)
	subject, _ := domain.ParseSubject(commit, tree)
	r.update(id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Submit(current.Run(), subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, r.clock.Now())
	})
}

func (r *rig) sendBackByMerge(id domain.TaskID, conflicts ...string) {
	r.t.Helper()
	r.submit(id)
	r.update(id, func(t domain.Task) (domain.Task, []domain.Event, error) {
		profile := domain.ProfileFor(t.Kind(), nil, t.Review())
		var receipts []domain.Receipt
		for _, g := range profile.Gates() {
			receipt, err := domain.NewReceipt(id, g.ID(), t.Submitted(), domain.VerdictPass, nil, r.clock.Now(), r.clock.Now())
			require.NoError(r.t, err)
			receipts = append(receipts, receipt)
		}
		verified, _, err := t.Settle(profile, receipts, r.clock.Now())
		require.NoError(r.t, err)
		return verified.MergeFailedOn("", "conflict", conflicts, t.Submitted().Commit(), r.clock.Now())
	})
}

func (r *rig) started() []string {
	var out []string
	for _, c := range r.starter.started() {
		out = append(out, c.task)
	}
	return out
}

func (r *rig) awaitStarted(n int) {
	r.t.Helper()
	eventually.Until(r.t, func() bool { return len(r.starter.started()) >= n }, 5*time.Second, 5*time.Millisecond)
}

func (r *rig) idle() {
	r.t.Helper()
	eventually.Until(r.t, func() bool { return r.svc.Idle() }, 5*time.Second, 5*time.Millisecond)
}

func TestKick_StartsTheDecidedTasksInOrderOnTheDecidedPersonas(t *testing.T) {
	r := newRig(t)
	a, b := r.goalTask("a"), r.goalTask("b")
	r.svc.Start()

	r.awaitStarted(2)

	require.Equal(t, []call{{a.String(), "dinesh"}, {b.String(), "bighead"}}, r.starter.started())
}

func TestKick_DoesNothingUntilTheServiceIsStarted(t *testing.T) {
	r := newRig(t)
	r.goalTask("a")

	r.svc.Kick()
	r.svc.Settled(t.Context(), domain.Task{})
	r.svc.Integrated(t.Context(), domain.Task{}, domain.Goal{})
	r.svc.Drain()

	require.Empty(t, r.starter.started())
}

func TestKick_DoesNothingAfterDrain(t *testing.T) {
	r := newRig(t)
	r.svc.Start()
	r.idle()
	r.svc.Drain()
	r.goalTask("a")

	r.svc.Kick()
	r.svc.Wait()

	require.Empty(t, r.starter.started())
}

func TestKick_NeverStartsAStandaloneTask(t *testing.T) {
	r := newRig(t)
	r.standaloneTask("by hand")
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.started())
	require.Empty(t, r.svc.Waiting(t.Context()), "a standalone task is not the scheduler's to explain")
}

func TestKick_ManyKicksDuringAPassMakeExactlyOneMorePass(t *testing.T) {
	r := newRig(t)
	r.starter.gate, r.starter.entered, r.starter.store = make(chan struct{}), make(chan struct{}, 1), r.store.Store
	first := r.goalTask("first")
	r.svc.Start()
	<-r.starter.entered
	require.EqualValues(t, 1, r.store.boards.Load())
	second := r.goalTask("second")

	for range 20 {
		r.svc.Kick()
	}
	close(r.starter.gate)
	r.idle()

	require.EqualValues(t, 2, r.store.boards.Load(), "one pass in flight plus exactly one more for the twenty kicks")
	require.Equal(t, []string{first.String(), second.String()}, r.started(), "the second pass saw what arrived during the first")
}

func TestKick_AKickAfterAPassEndedStartsAFreshPass(t *testing.T) {
	r := newRig(t)
	r.svc.Start()
	r.idle()
	require.EqualValues(t, 1, r.store.boards.Load())
	a := r.goalTask("a")

	r.svc.Kick()
	r.awaitStarted(1)

	require.Equal(t, []string{a.String()}, r.started())
}

func TestKick_ATickKicksEveryThirtySeconds(t *testing.T) {
	r := newRig(t)
	r.svc.Start()
	r.idle()
	eventually.Until(t, func() bool { return r.clock.pending() == 1 }, 5*time.Second, 5*time.Millisecond)
	a := r.goalTask("a")

	r.clock.advance(29 * time.Second)
	eventually.Never(t, func() bool { return len(r.starter.started()) > 0 }, 100*time.Millisecond, 10*time.Millisecond)
	r.clock.advance(time.Second)
	r.awaitStarted(1)

	require.Equal(t, []string{a.String()}, r.started())
	eventually.Until(t, func() bool { return r.clock.pending() == 1 }, 5*time.Second, 5*time.Millisecond, "the tick re-arms")
}

func TestPass_AStartErrorIsThatTasksProblemOnlyAndThePassKeepsGoing(t *testing.T) {
	r := newRig(t)
	bad, good := r.goalTask("bad"), r.goalTask("good")
	r.starter.fail(bad.String(), errors.New("clone failed: disk full\nsecond line"))
	r.svc.Start()

	r.awaitStarted(2)

	require.Equal(t, []string{bad.String(), good.String()}, r.started())
	r.idle()
	require.Contains(t, r.svc.Waiting(t.Context())[bad], "could not start: clone failed: disk full (trying again in 30s)")
	require.NotContains(t, r.svc.Waiting(t.Context())[bad], "second line")
}

func TestPass_AFailingTaskBacksOffThirtySecondsDoublingToFiveMinutesAndSuccessResets(t *testing.T) {
	r := newRig(t)
	bad := r.goalTask("bad")
	r.starter.fail(bad.String(), errors.New("boom"))
	r.svc.Start()
	r.idle()
	attempts := func() int { return len(r.starter.started()) }
	require.Equal(t, 1, attempts())

	r.svc.Kick()
	r.idle()
	require.Equal(t, 1, attempts(), "a kick inside the backoff does not retry")
	for i, delay := range []time.Duration{30 * time.Second, 60 * time.Second, 120 * time.Second, 240 * time.Second, 300 * time.Second, 300 * time.Second} {
		r.clock.advance(delay - time.Second)
		r.svc.Kick()
		r.idle()
		require.Equal(t, 1+i, attempts(), "one second early at step %d", i)
		r.clock.advance(time.Second)
		r.svc.Kick()
		r.awaitStarted(2 + i)
		r.idle()
	}

	r.starter.fail(bad.String(), nil)
	r.clock.advance(5 * time.Minute)
	r.svc.Kick()
	r.awaitStarted(8)
	r.idle()
	require.NotContains(t, r.svc.Waiting(t.Context()), bad)

	r.starter.fail(bad.String(), errors.New("boom again"))
	r.svc.Kick()
	r.awaitStarted(9)
	r.idle()
	require.Contains(t, r.svc.Waiting(t.Context())[bad], "(trying again in 30s)", "the delay starts over after a success")
}

func TestPass_ATaskThatIsNoLongerStartableForgetsItsBackoff(t *testing.T) {
	r := newRig(t)
	bad := r.goalTask("bad")
	r.starter.fail(bad.String(), errors.New("boom"))
	r.svc.Start()
	r.idle()
	r.activate(bad, "dinesh")
	r.svc.Kick()
	r.idle()
	r.release(bad)
	r.starter.fail(bad.String(), errors.New("boom"))

	r.svc.Kick()
	r.awaitStarted(2)
	r.idle()

	require.Contains(t, r.svc.Waiting(t.Context())[bad], "(trying again in 30s)")
}

func TestPass_ALanePausedOrFullPoolErrorEndsThePassWithNoBackoff(t *testing.T) {
	for name, cause := range map[string]error{
		"lane paused":   fmt.Errorf("conflict: %w", run.ErrLanePaused),
		"no room":       fmt.Errorf("conflict: %w", run.ErrRunBusy),
		"shutting down": fmt.Errorf("conflict: %w", run.ErrShuttingDown),
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			first, second := r.goalTask("first"), r.goalTask("second")
			r.starter.fail(first.String(), cause)
			r.svc.Start()
			r.idle()

			require.Equal(t, []string{first.String()}, r.started(), "the pass ended at the first refusal")
			require.NotContains(t, r.svc.Waiting(t.Context())[first], "could not start")
			r.starter.fail(first.String(), nil)
			r.svc.Kick()
			r.awaitStarted(3)
			require.Equal(t, []string{first.String(), first.String(), second.String()}, r.started(), "no backoff, the next kick tries again at once")
		})
	}
}

func TestPass_ATaskWhoseCLIIsBeingUpdatedWaitsAndTheTasksAfterItStart(t *testing.T) {
	r := newRig(t)
	first, second := r.goalTask("first"), r.goalTask("second")
	r.starter.fail(first.String(), fmt.Errorf("%w: %w", run.ErrBeingUpdated, run.ErrRunBusy))
	r.svc.Start()
	r.idle()

	require.Equal(t, []string{first.String(), second.String()}, r.started())
	require.NotContains(t, r.svc.Waiting(t.Context())[first], "could not start")
}

func TestPass_AFreeBuilderOnAnotherCLIGetsTheTaskWhileOneCLIIsBeingUpdated(t *testing.T) {
	r := newRig(t)
	_, err := r.store.UpdatePersona(t.Context(), "dinesh", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetRuntime(domain.RuntimeCodex, r.clock.Now())
	})
	require.NoError(t, err)
	r.runs.set(func(f *fakeRuns) { f.live.Updating = []domain.RuntimeKind{domain.RuntimeCodex} })
	id := r.goalTask("first")
	r.svc.Start()
	r.idle()

	require.Equal(t, []call{{id.String(), "bighead"}}, r.starter.started())
}

func TestPass_AnOpenLaneWithAPausedRunServiceAnswerStartsNothingWhenTheLaneIsPaused(t *testing.T) {
	r := newRig(t)
	r.goalTask("a")
	r.runs.set(func(f *fakeRuns) { f.paused = true })
	r.svc.Start()
	r.idle()

	require.Empty(t, r.started())
	require.Equal(t, map[domain.TaskID]string{domain.TaskID(uid(1)): "the usage lane is paused"}, r.svc.Waiting(t.Context()))

	r.runs.set(func(f *fakeRuns) { f.paused = false })
	r.svc.Kick()
	r.awaitStarted(1)
}

func TestPass_AnUnusableClaudeLeavesReadyTasksReadyWithTheReasonAndStartsThemOnceItPasses(t *testing.T) {
	r := newRig(t)
	a, b := r.goalTask("a"), r.goalTask("b")
	r.runs.set(func(f *fakeRuns) { f.unusable = "Claude Code is not signed in" })
	r.svc.Start()
	r.idle()

	require.Empty(t, r.started())
	require.Equal(t, map[domain.TaskID]string{a: "Claude Code is not signed in", b: "Claude Code is not signed in"}, r.svc.Waiting(t.Context()))
	for _, id := range []domain.TaskID{a, b} {
		stored, err := r.store.GetTask(t.Context(), id)
		require.NoError(t, err)
		require.Equal(t, domain.TaskStateReady, stored.State())
		require.Zero(t, stored.Attempts(), "a blocked check burns no attempt")
	}

	r.runs.set(func(f *fakeRuns) { f.unusable = "" })
	r.svc.Kick()
	r.awaitStarted(2)

	require.Equal(t, []call{{a.String(), "dinesh"}, {b.String(), "bighead"}}, r.starter.started())
	require.Empty(t, r.svc.Waiting(t.Context()))
}

func TestPass_ARefusalThatRacesTheCheckIsNoFaultAndTheNextKickStartsTheTask(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.starter.fail(a.String(), fmt.Errorf("conflict: %w: %w", run.ErrRuntimeUnusable, run.ErrLanePaused))
	r.svc.Start()
	r.idle()

	require.NotContains(t, r.svc.Waiting(t.Context())[a], "could not start")
	r.starter.fail(a.String(), nil)
	r.svc.Kick()
	r.awaitStarted(2)
}

func TestPass_AStoppedRunIsNotResumedWhileClaudeIsUnusableAndIsOnceItPasses(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.runs.set(func(f *fakeRuns) { f.unusable = "Claude Code was not found" })
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.resumed())
	require.Equal(t, "Claude Code was not found", r.svc.Waiting(t.Context())[a])

	r.runs.set(func(f *fakeRuns) { f.unusable = "" })
	r.svc.Kick()
	r.awaitResumed(1)
}

func TestPass_AStartedTaskKeepsItsPersonaBusyForTheNextDecision(t *testing.T) {
	r := newRig(t)
	r.starter.store = r.store.Store
	r.runs.set(func(f *fakeRuns) { f.live = run.LiveView{Limit: 3} })
	for range 6 {
		r.goalTask("t")
	}
	r.svc.Start()
	r.awaitStarted(3)
	r.idle()

	r.svc.Kick()
	r.idle()

	require.Len(t, r.started(), 4, "three slots filled by the first pass, the fourth builder takes the next one only when a slot is free")
}

func TestSnapshot_APersonaWithALiveRunOrAnActiveTaskIsBusy(t *testing.T) {
	r := newRig(t)
	standalone := r.standaloneTask("by hand")
	r.activate(standalone, "dinesh")
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 2, Limit: 4, Personas: []domain.PersonaID{"bighead", "gilfoyle"}}
	})
	a := r.goalTask("a")
	r.svc.Start()

	r.awaitStarted(1)

	require.Equal(t, []call{{a.String(), "carla"}}, r.starter.started(), "dinesh has an active standalone task and bighead a live run")
}

func TestSnapshot_APersonaAChangeWaitsForGetsNoNewTask(t *testing.T) {
	changes := map[string]func(domain.Persona, time.Time) (domain.Persona, []domain.Event){
		"going home": domain.Persona.WaitToGoHome,
		"waiting to be host": func(p domain.Persona, at time.Time) (domain.Persona, []domain.Event) {
			return p.WaitToHost(domain.RoleBuilder, at)
		},
		"changing role": func(p domain.Persona, at time.Time) (domain.Persona, []domain.Event) {
			return p.WaitForRole(domain.RoleQA, at)
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			_, err := r.store.UpdatePersonas(t.Context(), []domain.PersonaID{"dinesh"}, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
				waiting, events := change(rows[0], r.clock.Now())
				return []domain.Persona{waiting}, events, nil
			})
			require.NoError(t, err)
			a := r.goalTask("a")
			r.svc.Start()

			r.awaitStarted(1)

			require.Equal(t, []call{{a.String(), "bighead"}}, r.starter.started(), "dinesh is first in line but a change waits for them")
		})
	}
}

func TestSnapshot_ATaskWaitingForAReviewReservesASlotUnlessItsReviewerIsAlreadyRunning(t *testing.T) {
	r := newRig(t)
	verifying := r.goalTask("verifying")
	r.activate(verifying, "dinesh")
	r.submit(verifying)
	r.goalTask("next")
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gabe"}}
	})
	r.svc.Start()
	r.idle()

	require.Empty(t, r.started(), "the last slot is kept for the review")

	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gilfoyle"}}
	})
	r.svc.Kick()
	r.awaitStarted(1)
}

func TestSnapshot_AStalledReviewDoesNotReserveASlotForever(t *testing.T) {
	r := newRig(t)
	verifying := r.goalTask("verifying")
	r.activate(verifying, "dinesh")
	r.submit(verifying)
	gate, _ := domain.ParseGateID("review")
	r.update(verifying, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.CheckStalled(gate, "no reviewer", r.clock.Now())
	})
	r.goalTask("next")
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gabe"}}
	})
	r.svc.Start()

	r.awaitStarted(1)
}

type fakeWaits map[domain.TaskID]domain.Role

func (f fakeWaits) WaitingForReviewer() map[domain.TaskID]domain.Role { return f }

func TestSnapshot_AReviewThatWaitsForAReviewerToBeHiredKeepsNoSlotBackFromTheNextTask(t *testing.T) {
	r := newRig(t)
	verifying := r.goalTask("verifying")
	r.activate(verifying, "dinesh")
	r.submit(verifying)
	r.goalTask("next")
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gabe"}}
	})
	r.svc.WithReviews(fakeWaits{verifying: domain.RoleReviewer})
	r.svc.Start()

	r.awaitStarted(1)
}

func TestWaits_AConsultWithNobodyOfItsRoleSaysSoAndAsksToHireThatRole(t *testing.T) {
	r := newRig(t)
	verifying := r.goalTask("verifying")
	r.activate(verifying, "dinesh")
	r.submit(verifying)
	r.svc.WithReviews(fakeWaits{verifying: domain.RoleUX})

	reasons, needs := r.svc.Waits(t.Context())

	require.Equal(t, "no ux on the floor yet", reasons[verifying].Text)
	require.Equal(t, domain.RoleUX, reasons[verifying].Hire.Role)
	i := slices.IndexFunc(needs, func(n schedule.HireNeed) bool { return n.Role == domain.RoleUX })
	require.GreaterOrEqual(t, i, 0, "a ux hire is asked for")
	require.Equal(t, "1 task is waiting for a UX designer.", needs[i].Reason)
}

func (r *rig) planningGoal(id string, failed bool) {
	r.t.Helper()
	root, _ := domain.ParseGitHash(commit)
	brief, _ := domain.ParseBrief("Plan me")
	submitted, events := domain.SubmitGoal(domain.GoalID(id), r.project, brief, []domain.RootCommit{{Root: "demo", Commit: root}}, r.clock.Now())
	require.NoError(r.t, r.store.SaveGoal(r.t.Context(), submitted, events...))
	if failed {
		_, err := r.store.UpdateGoal(r.t.Context(), domain.GoalID(id), func(g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.PlanFailed("the host did not answer", r.clock.Now())
		})
		require.NoError(r.t, err)
	}
}

func TestSnapshot_APlanningGoalWhoseHostHasNoRunYetReservesASlotAndOnceTheHostIsLiveItsOwnRunCountsInstead(t *testing.T) {
	r := newRig(t)
	r.goalTask("next")
	r.planningGoal(uid(610), false)
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gabe"}}
	})
	r.svc.Start()
	r.idle()

	require.Empty(t, r.started(), "the last slot is kept for the host of the goal being planned")

	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "erlich"}}
	})
	r.svc.Kick()
	r.awaitStarted(1)
}

func TestSnapshot_AGoalWhosePlanFailedReservesNoSlot(t *testing.T) {
	r := newRig(t)
	r.goalTask("next")
	r.planningGoal(uid(610), true)
	r.runs.set(func(f *fakeRuns) {
		f.live = run.LiveView{Count: 3, Limit: 4, Personas: []domain.PersonaID{"bighead", "carla", "gabe"}}
	})
	r.svc.Start()

	r.awaitStarted(1)
}

func TestSnapshot_ATaskThatUsedAllItsAttemptsWaitsForTheOwner(t *testing.T) {
	r := newRig(t)
	spent := r.goalTask("spent")
	for range 3 {
		r.activate(spent, "dinesh")
		r.release(spent)
	}
	r.svc.Start()
	r.idle()

	require.Empty(t, r.started())
	require.Equal(t, "needs you: it has used its 3 attempts", r.svc.Waiting(t.Context())[spent])
	require.True(t, r.svc.Reasons(t.Context())[spent].NeedsYou)
}

func TestSnapshot_AMergeConflictCostsNoAttempt(t *testing.T) {
	r := newRig(t)
	unlucky := r.goalTask("unlucky")
	for range 2 {
		r.activate(unlucky, "dinesh")
		r.release(unlucky)
	}
	r.activate(unlucky, "dinesh")
	r.sendBackByMerge(unlucky, "a.go")
	require.NotContains(t, r.svc.Waiting(t.Context()), unlucky)

	r.activate(unlucky, "dinesh")
	r.release(unlucky)
	require.Equal(t, "needs you: it has used its 3 attempts", r.svc.Waiting(t.Context())[unlucky], "three runs ended without a merge conflict")
}

func TestSnapshot_AMergeThatFailedWithoutAConflictCostsAnAttempt(t *testing.T) {
	r := newRig(t)
	moved := r.goalTask("moved")
	for range 3 {
		r.activate(moved, "dinesh")
		r.sendBackByMerge(moved)
	}

	require.Equal(t, "needs you: it has used its 3 attempts", r.svc.Waiting(t.Context())[moved])
}

func TestObservers_SettledAndIntegratedKickAPass(t *testing.T) {
	r := newRig(t)
	r.svc.Start()
	r.idle()
	a := r.goalTask("a")

	r.svc.Settled(t.Context(), domain.Task{})
	r.awaitStarted(1)
	require.Equal(t, []string{a.String()}, r.started())
	r.activate(a, "dinesh")
	r.update(a, func(t domain.Task) (domain.Task, []domain.Event, error) {
		return t.Release(t.Run(), domain.ReleaseRunFailed, r.clock.Now())
	})
	r.starter.fail(a.String(), errors.New("hold"))
	b := r.goalTask("b")

	r.svc.Integrated(t.Context(), domain.Task{}, domain.Goal{})
	r.awaitStarted(3)
	require.Contains(t, r.started(), b.String())
}

func TestDrain_StopsAPassInFlightWaitsForItAndLeavesNoGoroutine(t *testing.T) {
	r := newRig(t)
	r.starter.gate, r.starter.entered = make(chan struct{}), make(chan struct{}, 1)
	r.goalTask("a")
	r.svc.Start()
	<-r.starter.entered

	r.svc.Drain()

	r.starter.mu.Lock()
	require.Equal(t, []error{context.Canceled}, r.starter.ctxErrs, "the start in flight saw the cancelled context")
	r.starter.mu.Unlock()
	r.svc.Kick()
	r.svc.Wait()
	r.svc.Drain()
	eventually.Until(t, func() bool { return !strings.Contains(stacks(), "schedule.(*Service)") }, 2*time.Second, 10*time.Millisecond, "no goroutine of the service is left: %s", stacks())
	require.Len(t, r.started(), 1)
}

func TestWaiting_ExplainsEveryUndecidedTaskWithTheDependencyChain(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("Write the API")
	b := r.goalTask("Write the docs", a)
	cancelled := r.goalTask("Old idea")
	r.update(cancelled, func(t domain.Task) (domain.Task, []domain.Event, error) { return t.Cancel(r.clock.Now()) })
	c := r.goalTask("Depends on the old idea", cancelled)
	r.runs.set(func(f *fakeRuns) { f.paused = true })

	got := r.svc.Waiting(t.Context())

	require.Equal(t, map[domain.TaskID]string{
		a: "the usage lane is paused",
		b: "waiting for Write the API",
		c: "needs you: waiting on Old idea, which was cancelled. Cancel this task too to finish the goal without it, or cancel the goal.",
	}, got)
}

func TestWaiting_ReadsTheBoardAfreshEveryTime(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.runs.set(func(f *fakeRuns) { f.paused = true })
	require.Contains(t, r.svc.Waiting(t.Context()), a)

	r.runs.set(func(f *fakeRuns) { f.paused = false })

	require.Empty(t, r.svc.Waiting(t.Context()), "a is now decided, so it is not waiting")
}

var _ roster.Repository = (*memory.Store)(nil)

func stacks() string {
	buf := make([]byte, 1<<16)
	return string(buf[:runtime.Stack(buf, true)])
}

func TestTick_UsesTheConfiguredPeriod(t *testing.T) {
	r := newRig(t)
	r.svc.WithTick(10 * time.Second)
	r.svc.Start()
	r.idle()
	eventually.Until(t, func() bool { return r.clock.pending() == 1 }, 5*time.Second, 5*time.Millisecond)
	a := r.goalTask("a")

	r.clock.advance(10 * time.Second)
	r.awaitStarted(1)

	require.Equal(t, []string{a.String()}, r.started())
}

func (r *rig) stopRunOf(id domain.TaskID) {
	r.t.Helper()
	current, err := r.store.GetTask(r.t.Context(), id)
	require.NoError(r.t, err)
	r.runs.set(func(f *fakeRuns) { f.stoppedIDs = append(f.stoppedIDs, current.Run()) })
}

func (r *rig) awaitResumed(n int) {
	r.t.Helper()
	eventually.Until(r.t, func() bool { return len(r.starter.resumed()) >= n }, 5*time.Second, 5*time.Millisecond)
}

func TestPass_AGoalTaskWhoseRunStoppedIsResumedOnItsOwnAndNotStartedAgain(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.svc.Start()

	r.awaitResumed(1)
	r.idle()

	require.Equal(t, []string{a.String()}, r.starter.resumed())
	require.Empty(t, r.started())
}

func TestPass_AStandaloneTaskWhoseRunStoppedWaitsForTheOwner(t *testing.T) {
	r := newRig(t)
	alone := r.standaloneTask("alone")
	r.activate(alone, "dinesh")
	r.stopRunOf(alone)
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.resumed())
}

func TestPass_ALanePausedHoldsTheResumeUntilTheLaneOpens(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.runs.set(func(f *fakeRuns) { f.paused = true })
	r.svc.Start()
	r.idle()

	require.Empty(t, r.starter.resumed())
	require.Equal(t, "the usage lane is paused", r.svc.Waiting(t.Context())[a])

	r.runs.set(func(f *fakeRuns) { f.paused = false })
	r.svc.Kick()
	r.awaitResumed(1)
}

func TestPass_AResumeThatKeepsFailingBacksOffAndThenAsksTheOwner(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.starter.failResume(a.String(), errors.New("resume: the session is gone\nsecond line"))
	r.svc.Start()
	r.idle()
	require.Len(t, r.starter.resumed(), 1)
	require.Equal(t, "could not resume: resume: the session is gone (trying again in 30s)", r.svc.Waiting(t.Context())[a])

	r.svc.Kick()
	r.idle()
	require.Len(t, r.starter.resumed(), 1, "a kick inside the backoff does not resume again")
	r.clock.advance(30 * time.Second)
	r.svc.Kick()
	r.awaitResumed(2)
	r.idle()
	r.clock.advance(time.Minute)
	r.svc.Kick()
	r.awaitResumed(3)
	r.idle()

	require.Equal(t, schedule.StoppedRunNeedsYou, r.svc.Waiting(t.Context())[a])
	r.clock.advance(time.Hour)
	r.svc.Kick()
	r.idle()
	require.Len(t, r.starter.resumed(), 3, "every resume is used, the owner decides")
}

func TestPass_ARunThatKeepsDyingAfterEveryResumeAsksTheOwnerAfterThree(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.svc.Start()
	for i := 1; i <= 3; i++ {
		r.awaitResumed(i)
		r.idle()
		r.svc.Kick()
		r.idle()
	}

	require.Len(t, r.starter.resumed(), 3)
	require.Equal(t, schedule.StoppedRunNeedsYou, r.svc.Waiting(t.Context())[a])
}

func TestPass_ATaskThatLeftTheActiveStateForgetsItsResumes(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.svc.Start()
	for i := 1; i <= 3; i++ {
		r.awaitResumed(i)
		r.idle()
		r.svc.Kick()
		r.idle()
	}
	r.release(a)
	r.runs.set(func(f *fakeRuns) { f.stoppedIDs = nil })
	r.svc.Kick()
	r.idle()
	r.activate(a, "dinesh")
	r.stopRunOf(a)

	r.svc.Kick()
	r.awaitResumed(4)
}

func TestPass_ABusyPersonaOnResumeIsTriedAgainSoonWithoutBackoff(t *testing.T) {
	r := newRig(t)
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.stopRunOf(a)
	r.starter.failResume(a.String(), fmt.Errorf("conflict: %w", run.ErrRunBusy))
	r.svc.Start()
	r.awaitResumed(1)
	r.idle()
	require.NotContains(t, r.svc.Waiting(t.Context())[a], "could not resume")

	r.starter.failResume(a.String(), nil)
	eventually.Until(t, func() bool {
		r.clock.advance(3 * time.Second)
		return len(r.starter.resumed()) >= 2
	}, 5*time.Second, 10*time.Millisecond, "the pass is tried again by itself")
}

func TestPass_ThreeFailedStartsInARowAskTheOwnerWithTheLastErrorAndASuccessResetsTheCount(t *testing.T) {
	r := newRig(t)
	bad := r.goalTask("bad")
	r.starter.fail(bad.String(), errors.New("prepare the workspace: disk full"))
	r.svc.Start()
	r.idle()
	require.Equal(t, "could not start: prepare the workspace: disk full (trying again in 30s)", r.svc.Waiting(t.Context())[bad])
	require.False(t, r.svc.Reasons(t.Context())[bad].NeedsYou, "one failure retries by itself")
	r.clock.advance(30 * time.Second)
	r.svc.Kick()
	r.awaitStarted(2)
	r.idle()
	require.Equal(t, "could not start: prepare the workspace: disk full (trying again in 1m0s)", r.svc.Waiting(t.Context())[bad])

	r.starter.fail(bad.String(), errors.New("prepare the workspace: still full"))
	r.clock.advance(time.Minute)
	r.svc.Kick()
	r.awaitStarted(3)
	r.idle()

	require.Equal(t, "needs you: could not start after 3 tries: prepare the workspace: still full (trying again in 2m0s)", r.svc.Waiting(t.Context())[bad])
	require.True(t, r.svc.Reasons(t.Context())[bad].NeedsYou)

	r.starter.fail(bad.String(), nil)
	r.clock.advance(2 * time.Minute)
	r.svc.Kick()
	r.awaitStarted(4)
	r.idle()
	r.starter.fail(bad.String(), errors.New("boom"))
	r.svc.Kick()
	r.awaitStarted(5)
	r.idle()
	require.Equal(t, "could not start: boom (trying again in 30s)", r.svc.Waiting(t.Context())[bad], "a success started the count over")
}

func TestSnapshot_ManyPlanningGoalsReserveNoMoreSlotsThanThereAreIdleHosts(t *testing.T) {
	r := newRig(t)
	r.goalTask("a")
	r.goalTask("b")
	r.goalTask("c")
	for i := range 3 {
		r.planningGoal(uid(610+i), false)
	}
	r.runs.set(func(f *fakeRuns) { f.live = run.LiveView{Count: 0, Limit: 4} })
	r.svc.Start()
	r.awaitStarted(3)
	r.idle()

	require.Len(t, r.started(), 3, "one host persona can plan one goal at a time, so only one slot is kept for hosts: four slots, one for the host, three builders")
}
