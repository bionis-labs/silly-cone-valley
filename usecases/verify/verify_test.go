package verify_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
	"github.com/bionis-labs/silly-cone-valley/usecases/verify"
)

const (
	commitA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	commitB = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	runUID  = "11111111-1111-4111-8111-111111111111"
	taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

type env struct{}

func (env) Now() time.Time { return at }

func (env) NewID() string { return "00000000-0000-4000-8000-000000000001" }

type checker struct {
	mu       sync.Mutex
	calls    int
	known    [][]domain.Receipt
	failing  string
	rules    []domain.RuleCount
	notes    []string
	reuse    bool
	err      error
	partial  int
	started  chan struct{}
	block    chan struct{}
	during   func()
	ctxErrs  []error
	profile  domain.GateProfile
	subjects []domain.Subject
}

func (c *checker) Check(ctx context.Context, t domain.Task, _ domain.Project, profile domain.GateProfile, known []domain.Receipt) ([]domain.Receipt, error) {
	c.mu.Lock()
	c.calls++
	c.known = append(c.known, known)
	c.subjects = append(c.subjects, t.Submitted())
	started, block, during := c.started, c.block, c.during
	c.mu.Unlock()
	if started != nil {
		started <- struct{}{}
	}
	if during != nil {
		during()
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			c.mu.Lock()
			c.ctxErrs = append(c.ctxErrs, ctx.Err())
			c.mu.Unlock()
			return nil, ctx.Err()
		}
	}
	var made []domain.Receipt
	if c.reuse {
		return nil, c.err
	}
	for i, g := range profile.Gates() {
		if g.Kind() == domain.GateReview {
			break
		}
		if c.partial > 0 && i >= c.partial {
			return made, c.err
		}
		verdict := domain.VerdictPass
		if g.ID().String() == c.failing {
			verdict = domain.VerdictFail
		}
		var evidence []domain.Evidence
		if verdict == domain.VerdictFail && c.rules != nil {
			evidence = []domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "rules", Rules: c.rules}}
		}
		if g.ID().String() == "guard" && c.notes != nil {
			evidence = append(evidence, domain.Evidence{Kind: domain.EvidenceDiff, Summary: "notes", Notes: c.notes})
		}
		r, err := domain.NewReceipt(t.ID(), g.ID(), t.Submitted(), verdict, evidence, at, at.Add(time.Second))
		if err != nil {
			return nil, err
		}
		made = append(made, r)
		if verdict == domain.VerdictFail {
			break
		}
	}
	return made, c.err
}

type observer struct {
	mu      sync.Mutex
	settled []domain.Task
}

func (o *observer) Settled(_ context.Context, t domain.Task) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.settled = append(o.settled, t)
}

func (o *observer) states() []domain.TaskState {
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []domain.TaskState
	for _, t := range o.settled {
		out = append(out, t.State())
	}
	return out
}

type rig struct {
	svc      *verify.Service
	store    *memory.Store
	checker  *checker
	observer *observer
	reviewer *reviewer
	profile  domain.GateProfile
	task     domain.Task
}

func newRig(t *testing.T) *rig {
	t.Helper()
	return newRigWith(t, domain.KindCode)
}

func newRigWith(t *testing.T, kind domain.TaskKind) *rig {
	t.Helper()
	store := memory.NewStore()
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project))
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, projectID, contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := ready.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), submitted))
	r := &rig{store: store, checker: &checker{}, observer: &observer{}, reviewer: &reviewer{verdict: approved(t)}, profile: domain.ProfileFor(kind, project.Roots(), domain.ReviewChoice{}), task: submitted}
	r.svc = verify.New(store, r.checker, env{}).WithObserver(r.observer).WithReviewer(r.reviewer)
	t.Cleanup(r.svc.Drain)
	return r
}

func (r *rig) stored(t *testing.T) domain.Task {
	t.Helper()
	got, err := r.store.GetTask(t.Context(), r.task.ID())
	require.NoError(t, err)
	return got
}

func (r *rig) events(t *testing.T) []string {
	t.Helper()
	entries, err := r.store.After(t.Context(), 0, 100)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func TestVerify_EveryGatePassingMakesTheTaskVerifiedAndKeepsTheReceipts(t *testing.T) {
	r := newRig(t)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Equal(t, domain.TaskStateVerified, r.stored(t).State())
	receipts, err := r.store.Receipts(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Len(t, receipts, 3)
	require.Equal(t, []string{"receipt.recorded", "receipt.recorded", "receipt.recorded", "task.verified"}, r.events(t))
	require.Equal(t, []domain.TaskState{domain.TaskStateVerified}, r.observer.states())
}

func TestVerify_AFailedGateSendsTheTaskBackWithItsReceipts(t *testing.T) {
	r := newRig(t)
	r.checker.failing = "checklist"

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Equal(t, []string{"receipt.recorded", "receipt.recorded", "task.changes_requested"}, r.events(t))
	require.Equal(t, []domain.TaskState{domain.TaskStateChangesRequested}, r.observer.states())
}

func TestVerify_ChecksThatCannotRunLeaveTheTaskVerifyingAndKeepWhatDidFinish(t *testing.T) {
	r := newRig(t)
	r.checker.partial, r.checker.err = 1, errors.New("no jail on this machine")

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorContains(t, err, "no jail on this machine")
	require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
	receipts, _ := r.store.Receipts(t.Context(), r.task.ID())
	require.Len(t, receipts, 1)
	require.Empty(t, r.observer.states())
}

func TestVerify_ARetryHandsTheCheckerTheReceiptsAlreadyMade(t *testing.T) {
	r := newRig(t)
	r.checker.partial, r.checker.err = 1, errors.New("interrupted")
	_, err := r.svc.Verify(t.Context(), r.task.ID())
	require.Error(t, err)
	r.checker.partial, r.checker.err = 0, nil

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Len(t, r.checker.known, 2)
	require.Empty(t, r.checker.known[0])
	require.Len(t, r.checker.known[1], 1)
}

func TestVerify_ATaskThatIsNotVerifyingIsLeftAlone(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.Verify(t.Context(), r.task.ID())
	require.NoError(t, err)
	r.checker.calls = 0

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Zero(t, r.checker.calls)
	require.Len(t, r.observer.states(), 1)
}

func TestVerify_ATaskThatDoesNotExistIsNotFound(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Verify(t.Context(), "00000000-0000-4000-8000-0000000000ff")

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestQueue_RunsTheCheckInTheBackgroundOnceEvenWhenAskedTwice(t *testing.T) {
	r := newRig(t)
	r.checker.started = make(chan struct{}, 4)
	r.checker.block = make(chan struct{})

	r.svc.Queue(r.task.ID())
	<-r.checker.started
	r.svc.Queue(r.task.ID())
	close(r.checker.block)
	r.svc.Wait()

	require.Equal(t, 1, r.checker.calls)
	require.Equal(t, domain.TaskStateVerified, r.stored(t).State())
}

func TestRecover_QueuesOnlyTheTasksThatWereBeingChecked(t *testing.T) {
	r := newRig(t)
	other, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99")
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "Idle"})
	idle, _ := domain.CreateTask(other, r.task.ProjectID(), contract, at)
	require.NoError(t, r.store.SaveTask(t.Context(), idle))

	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	require.Equal(t, 1, r.checker.calls)
	require.Equal(t, domain.TaskStateVerified, r.stored(t).State())
}

func TestDrain_CancelsAChecksThatIsStillRunning(t *testing.T) {
	r := newRig(t)
	r.checker.started = make(chan struct{}, 1)
	r.checker.block = make(chan struct{})
	r.svc.Queue(r.task.ID())
	<-r.checker.started

	r.svc.Drain()

	require.Equal(t, []error{context.Canceled}, r.checker.ctxErrs)
	require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
}

type tree struct {
	changed []string
}

func (f *tree) Listing(context.Context, string, domain.GitHash) (gate.Listing, error) {
	return gate.Listing{}, nil
}

func (f *tree) Contents(context.Context, string, []gate.Entry) ([][]byte, error) { return nil, nil }

func (f *tree) Changes(_ context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error) {
	f.changed = append(f.changed, root+" "+base.String()+".."+head.Commit().String())
	return nil, nil
}

func TestNewChecker_RunsTheGatesOfTheProfileOnTheTasksCommitInTheProjectsRepository(t *testing.T) {
	r := newRig(t)
	fake := &tree{}
	checker := verify.NewChecker(gate.New(fake, env{}))
	project, err := r.store.GetProject(t.Context(), r.task.ProjectID())
	require.NoError(t, err)

	made, err := checker.Check(t.Context(), r.task, project, r.profile, nil)

	require.NoError(t, err)
	require.Len(t, made, 2)
	require.Equal(t, []string{"guard", "checklist"}, []string{made[0].Gate().String(), made[1].Gate().String()})
	require.Equal(t, []string{project.Home().Repository().String() + " " + commitA + ".." + commitB}, fake.changed)
}

func mustBrief(t *testing.T) domain.Brief {
	t.Helper()
	brief, err := domain.ParseBrief("Add a thing")
	require.NoError(t, err)
	return brief
}

func (r *rig) lastEvent(t *testing.T) domain.Event {
	t.Helper()
	history, err := r.store.TaskHistory(t.Context(), r.task.ID(), 0, 100)
	require.NoError(t, err)
	require.NotEmpty(t, history)
	return history[len(history)-1].Event
}

func TestVerify_AnErrorBeforeAnyVerdictLeavesAStalledNoteTheRetrierCanFind(t *testing.T) {
	r := newRig(t)
	r.checker.err = errors.New("no jail on this machine")

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.Error(t, err)
	stored := r.stored(t)
	require.Equal(t, domain.TaskStateVerifying, stored.State())
	require.Equal(t, "verify", stored.Stalled())
	stalled, ok := r.lastEvent(t).(domain.TaskCheckStalled)
	require.True(t, ok, "the task history ends with the stalled check")
	require.Equal(t, "verify", stalled.Gate)
	require.Equal(t, r.task.Submitted().Commit().String(), stalled.Commit)
}

func TestVerify_ARetryAfterAStalledCheckSettlesTheTaskAndClearsTheNote(t *testing.T) {
	r := newRig(t)
	r.checker.err = errors.New("no jail on this machine")
	_, err := r.svc.Verify(t.Context(), r.task.ID())
	require.Error(t, err)
	r.checker.err = nil

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Empty(t, r.stored(t).Stalled())
}

func TestVerify_ADrainedCheckLeavesNoStalledNote(t *testing.T) {
	r := newRig(t)
	r.checker.started = make(chan struct{}, 1)
	r.checker.block = make(chan struct{})
	r.svc.Queue(r.task.ID())
	<-r.checker.started

	r.svc.Drain()

	require.Empty(t, r.stored(t).Stalled())
}

func TestQueue_AfterDrainStartsNothingSoAShutdownNeverRacesItsOwnWaitGroup(t *testing.T) {
	r := newRig(t)

	r.svc.Drain()
	r.svc.Queue(r.task.ID())
	r.svc.Wait()

	require.Zero(t, r.checker.calls, "nothing started after the drain began")
	require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
}
