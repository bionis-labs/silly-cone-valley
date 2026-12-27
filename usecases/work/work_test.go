package work_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const (
	commitA = "a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1"
	commitB = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
	treeB   = "d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4"
	taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var at = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

type counterEnv struct {
	mu sync.Mutex
	n  int
}

func (e *counterEnv) Now() time.Time { return at }

func (e *counterEnv) NewID() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

type source struct {
	missing     []domain.RootCommit
	mu          sync.Mutex
	prepared    []string
	prepareErr  error
	pin         domain.Pin
	head        domain.Subject
	heads       map[string]domain.Subject
	headErr     error
	goals       []domain.GoalID
	headAt      []string
	prepareHook func()
	reports     []committedReport
	commitErr   error
	folders     map[domain.RootID]domain.RootSubject
}

func (s *source) Folder(_ context.Context, _ domain.Task, root domain.Root) (domain.RootSubject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed, ok := s.folders[root.ID()]
	if !ok {
		return domain.RootSubject{Root: root.ID()}, nil
	}
	return changed, nil
}

type committedReport struct {
	task   domain.TaskID
	author domain.PersonaID
	body   string
}

func (s *source) BaseCommit(context.Context, domain.Root) (domain.GitHash, error) {
	return domain.ParseGitHash(commitA)
}

func (s *source) Prepare(_ context.Context, t domain.Task, p domain.Project, persona domain.Persona, goal domain.Goal) (work.Prepared, error) {
	s.mu.Lock()
	hook := s.prepareHook
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.goals = append(s.goals, goal.ID())
	s.prepared = append(s.prepared, t.ID().String()+" "+p.Name().String()+" "+persona.ID().String())
	if s.prepareErr != nil {
		return work.Prepared{}, s.prepareErr
	}
	return work.Prepared{Root: p.Home().Repository().TaskWorktree(t.ID()), Pin: s.pin, Missing: s.missing}, nil
}

func (s *source) Head(_ context.Context, repository domain.Repository, _ domain.Branch) (domain.Subject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.headAt = append(s.headAt, repository.String())
	if head, ok := s.heads[repository.String()]; ok {
		return head, s.headErr
	}
	return s.head, s.headErr
}

func (s *source) CommitReport(_ context.Context, t domain.Task, _ domain.Project, author domain.Persona, report string) (domain.Subject, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports = append(s.reports, committedReport{task: t.ID(), author: author.ID(), body: report})
	return s.head, s.commitErr
}

type runs struct {
	mu          sync.Mutex
	started     []work.StartRun
	startErr    error
	closed      []domain.RunID
	stopped     []domain.RunID
	stopErr     error
	resumed     []domain.RunID
	states      map[domain.RunID]string
	openErr     error
	stopHook    func(domain.RunID)
	canStartErr error
	startHook   func()
}

func (r *runs) Start(_ context.Context, req work.StartRun) error {
	r.mu.Lock()
	r.started = append(r.started, req)
	hook, err := r.startHook, r.startErr
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	if err == nil {
		r.mu.Lock()
		r.states[req.RunID] = "live"
		r.mu.Unlock()
	}
	return err
}

func (r *runs) Open(_ context.Context, id domain.RunID, _ work.Agent) (run.GatewayAccess, error) {
	if r.openErr != nil {
		return run.GatewayAccess{}, r.openErr
	}
	return run.GatewayAccess{MCPConfig: `{"mcpServers":{}}`, Env: []string{"SCV_MCP_TOKEN=" + id.String()[:8]}}, nil
}

func (r *runs) OpenResearch(_ context.Context, id domain.RunID, _ work.ResearchAgent) (run.GatewayAccess, error) {
	if r.openErr != nil {
		return run.GatewayAccess{}, r.openErr
	}
	return run.GatewayAccess{MCPConfig: `{"mcpServers":{"research":true}}`, Env: []string{"SCV_MCP_TOKEN=" + id.String()[:8]}}, nil
}

func (r *runs) Close(id domain.RunID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = append(r.closed, id)
}

func (r *runs) Stop(_ context.Context, id domain.RunID) error {
	r.mu.Lock()
	r.stopped = append(r.stopped, id)
	hook, err := r.stopHook, r.stopErr
	r.mu.Unlock()
	if hook != nil {
		hook(id)
	}
	return err
}

func (r *runs) CanStart(context.Context, domain.PersonaID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.canStartErr
}

func (r *runs) Resume(_ context.Context, id domain.RunID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resumed = append(r.resumed, id)
	return nil
}

func (r *runs) State(_ context.Context, id domain.RunID) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, ok := r.states[id]
	return state, ok, nil
}

func (r *runs) startCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.started)
}

type rig struct {
	svc     *work.Service
	store   *memory.Store
	source  *source
	runs    *runs
	queued  chan domain.TaskID
	profile domain.GateProfile
	project domain.Project
}

func newRig(t *testing.T) *rig {
	t.Helper()
	base, err := domain.ParseGitHash(commitA)
	require.NoError(t, err)
	head, err := domain.ParseSubject(commitB, treeB)
	require.NoError(t, err)
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	name, _ := domain.ParseName("Silly-Cone Valley")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project))
	r := &rig{
		store: store, source: &source{pin: domain.NewPin([]domain.RootCommit{{Root: project.Home().ID(), Commit: base}}), head: head}, runs: &runs{states: map[domain.RunID]string{}},
		queued: make(chan domain.TaskID, 8), profile: domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{}), project: project,
	}
	r.svc = work.New(store, r.source, r.runs, &counterEnv{}).AfterSubmit(func(id domain.TaskID) { r.queued <- id })
	t.Cleanup(r.svc.Drain)
	return r
}

func (r *rig) readyTask(t *testing.T) domain.Task {
	t.Helper()
	id, err := domain.ParseTaskID(taskUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{
		Title: "Add rate limiting", Objective: "429 over the limit", Criteria: []string{"returns 429", "configurable"}, Constraints: []string{"keep signatures"}, Scope: []string{"internal/**"},
	})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, r.project.ID(), contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), ready))
	return ready
}

func (r *rig) started(t *testing.T) domain.Task {
	t.Helper()
	ready := r.readyTask(t)
	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})
	require.NoError(t, err)
	got, err := r.store.GetTask(t.Context(), ready.ID())
	require.NoError(t, err)
	return got
}

func (r *rig) stored(t *testing.T, id domain.TaskID) domain.Task {
	t.Helper()
	got, err := r.store.GetTask(t.Context(), id)
	require.NoError(t, err)
	return got
}

func (r *rig) eventNames(t *testing.T) []string {
	t.Helper()
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	return names
}

func checklist() []domain.ChecklistEntry {
	return []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "TestLimit"}, {Criterion: "a2", Met: true, Evidence: "config"}}
}

func TestStart_PreparesTheWorkspaceMakesTheTaskActiveAndStartsARunWithTheContract(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)

	view, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.NoError(t, err)
	require.Equal(t, "active", view.State)
	require.Equal(t, 1, view.Attempts)
	require.Equal(t, []string{taskUID + " Silly-Cone Valley erlich"}, r.source.prepared)
	require.Len(t, r.runs.started, 1)
	started := r.runs.started[0]
	require.Equal(t, domain.RunID(view.Run), started.RunID)
	require.Equal(t, domain.PersonaID("erlich"), started.Persona.ID())
	require.Equal(t, "/home/me/repo/.scv/worktrees/"+taskUID, started.Workspace)
	require.Equal(t, work.Place{Worktree: "/home/me/repo/.scv/worktrees/" + taskUID, Shared: "/home/me/repo/.scv/shared", Backup: "/home/me/repo/.scv/backup/" + taskUID, Roots: []domain.RootPlace{{Root: "repo", Folder: "/home/me/repo/.scv/worktrees/" + taskUID, Branch: domain.TaskID(taskUID).Branch()}}}, started.Place)
	require.NotNil(t, started.Agent)
	for _, want := range []string{"Add rate limiting", "429 over the limit", "a1. returns 429", "a2. configurable", "keep signatures", "internal/**", "scv/" + taskUID, "mcp__scv__work_submit", "mcp__scv__work_block"} {
		require.Contains(t, started.Prompt, want)
	}
	stored := r.stored(t, ready.ID())
	require.Equal(t, domain.TaskStateActive, stored.State())
	require.Equal(t, r.source.pin, stored.Pin())
	require.Equal(t, []string{"task.started"}, r.eventNames(t))
}

func TestStart_RefusesATaskThatCannotStartBeforeTouchingAnything(t *testing.T) {
	r := newRig(t)
	id, _ := domain.ParseTaskID(taskUID)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "Idea"})
	draft, _ := domain.CreateTask(id, r.project.ID(), contract, at)
	require.NoError(t, r.store.SaveTask(t.Context(), draft))

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: taskUID, PersonaID: "erlich"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Empty(t, r.source.prepared)
	require.Zero(t, r.runs.startCount())
}

func TestStart_RefusesSomeoneAChangeWaitsForAndLeavesTheTaskReady(t *testing.T) {
	cases := []struct {
		name   string
		change func(domain.Persona) (domain.Persona, []domain.Event)
		says   string
	}{
		{"going home", func(p domain.Persona) (domain.Persona, []domain.Event) { return p.WaitToGoHome(at) }, "Dinesh goes home when they finish, so they take no new task"},
		{"waiting to be host", func(p domain.Persona) (domain.Persona, []domain.Event) { return p.WaitToHost(domain.RoleBuilder, at) }, "Dinesh becomes the host when they finish, so they take no new task. Cancel the swap to give them one"},
		{"changing role", func(p domain.Persona) (domain.Persona, []domain.Event) { return p.WaitForRole(domain.RoleQA, at) }, "Dinesh becomes a QA engineer when they finish, so they take no new task. Cancel the change to give them one"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			ready := r.readyTask(t)
			_, err := r.store.UpdatePersonas(t.Context(), []domain.PersonaID{"dinesh"}, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
				waiting, events := c.change(rows[0])
				return []domain.Persona{waiting}, events, nil
			})
			require.NoError(t, err)

			_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "dinesh"})

			require.ErrorIs(t, err, domain.ErrConflict)
			require.ErrorContains(t, err, c.says)
			require.Empty(t, r.source.prepared)
			require.Zero(t, r.runs.startCount())
			require.Equal(t, domain.TaskStateReady, r.stored(t, ready.ID()).State())
		})
	}
}

func TestStart_RefusesBadIdsAndUnknownPersonasAndTasks(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: "nope", PersonaID: "erlich"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "Not A Persona"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "nobody"})
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: "00000000-0000-4000-8000-0000000000ff", PersonaID: "erlich"})
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Empty(t, r.source.prepared)
}

func TestStart_AWorkspaceThatCannotBePreparedLeavesTheTaskReady(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.source.prepareErr = errors.New("project.json: unknown member")

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.ErrorContains(t, err, "unknown member")
	require.Equal(t, domain.TaskStateReady, r.stored(t, ready.ID()).State())
	require.Zero(t, r.runs.startCount())
}

func TestStart_ARunThatWillNotStartReleasesTheTaskAndClosesItsTools(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.runs.startErr = run.ErrRunBusy

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.ErrorIs(t, err, run.ErrRunBusy)
	stored := r.stored(t, ready.ID())
	require.Equal(t, domain.TaskStateReady, stored.State())
	require.Empty(t, stored.Run())
	require.Len(t, r.runs.closed, 1)
	require.Contains(t, r.eventNames(t), "task.released")
}

func TestStart_ARestartAfterChangesWereRequestedTellsTheAgentWhatFailed(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	submitted, _, err := started.Submit(started.Run(), r.source.head, checklist(), at)
	require.NoError(t, err)
	build, _ := domain.ParseGateID("guard")
	receipt, err := domain.NewReceipt(started.ID(), build, r.source.head, domain.VerdictFail,
		[]domain.Evidence{{Kind: domain.EvidenceDiff, Summary: "exit 2 after 3s\n--- FAIL: TestLimit"}}, at, at.Add(time.Second))
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), receipt))
	changes, _, err := submitted.Settle(r.profile, []domain.Receipt{receipt}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), changes))

	view, err := r.svc.Start(t.Context(), work.StartInput{TaskID: started.ID().String(), PersonaID: "erlich"})

	require.NoError(t, err)
	require.Equal(t, 2, view.Attempts)
	prompt := r.runs.started[1].Prompt
	require.Contains(t, prompt, "attempt 2")
	require.Contains(t, prompt, "check guard: exit 2 after 3s")
	require.Contains(t, prompt, "--- FAIL: TestLimit")
}

func TestStart_AChangedBaseIsRefusedAndNoRunStarts(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	submitted, _, err := started.Submit(started.Run(), r.source.head, checklist(), at)
	require.NoError(t, err)
	failing, _ := domain.ParseGateID("guard")
	receipt, _ := domain.NewReceipt(started.ID(), failing, r.source.head, domain.VerdictFail, nil, at, at)
	changes, _, err := submitted.Settle(r.profile, []domain.Receipt{receipt}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), changes))
	other, _ := domain.ParseGitHash(strings.Repeat("e5", 20))
	r.source.pin = domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: other}})
	before := r.runs.startCount()

	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: started.ID().String(), PersonaID: "erlich"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, before, r.runs.startCount())
	require.Equal(t, domain.TaskStateChangesRequested, r.stored(t, started.ID()).State())
}

func TestSubmit_TakesTheBranchHeadMovesTheTaskToVerifyingStopsTheRunAndOnlyThenQueuesTheChecks(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	stopped := make(chan struct{})
	proceed := make(chan struct{})
	var release sync.Once
	t.Cleanup(func() { release.Do(func() { close(proceed) }) })
	r.runs.stopHook = func(domain.RunID) {
		close(stopped)
		<-proceed
	}

	got, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.NoError(t, err)
	require.Equal(t, commitB, got.Commit.String())
	<-stopped
	select {
	case <-r.queued:
		t.Fatal("the checks were queued before the run had been stopped")
	case <-time.After(100 * time.Millisecond):
	}
	release.Do(func() { close(proceed) })
	require.Equal(t, started.ID(), <-r.queued)
	stored := r.stored(t, started.ID())
	require.Equal(t, domain.TaskStateVerifying, stored.State())
	require.Equal(t, r.source.head, stored.Submitted())
	require.Equal(t, []domain.RunID{started.Run()}, r.runs.stopped)
	require.Equal(t, []string{"/home/me/repo"}, r.source.headAt, "the branch is read from the owner's repository")
}

func TestSubmit_NothingCommittedIsRefusedAndTheRunKeepsGoing(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	base, _ := domain.ParseSubject(commitA, treeB)
	r.source.head = base

	_, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "commit your work first")
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
	require.Empty(t, r.runs.stopped)
}

func TestSubmit_AChecklistThatDoesNotCoverTheCriteriaIsRefusedAndTheRunKeepsGoing(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	_, err := r.svc.Submit(t.Context(), started.Run(), checklist()[:1], domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
	require.Empty(t, r.runs.stopped)
	require.Empty(t, r.queued)
}

func TestSubmit_ARunThatIsNotTheActiveRunOfAnyTaskIsRefused(t *testing.T) {
	r := newRig(t)
	r.started(t)

	_, err := r.svc.Submit(t.Context(), "00000000-0000-4000-8000-0000000000ff", checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, work.ErrNoActiveRun)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestSubmit_ABranchThatCannotBeReadIsAnError(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	r.source.headErr = errors.New("unknown revision")

	_, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorContains(t, err, "unknown revision")
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
}

func TestBlock_RecordsWhyMakesTheTaskBlockedAndStopsTheRunWithoutQueuingChecks(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	_, err := r.svc.Block(t.Context(), started.Run(), "need the API key", "")
	require.NoError(t, err)
	r.svc.Wait()

	stored := r.stored(t, started.ID())
	require.Equal(t, domain.TaskStateReady, stored.State())
	require.True(t, stored.Blocked())
	require.Equal(t, "need the API key", stored.Blocker())
	require.Equal(t, []domain.RunID{started.Run()}, r.runs.stopped)
	require.Empty(t, r.queued)
}

func TestBlock_AnAgentsOwnReasonThatStartsLikeAnEngineStopIsWrittenAsABlockNotAStop(t *testing.T) {
	for _, reason := range []string{"Stopped: the API key is missing", "  Stopped: the API key is missing"} {
		r := newRig(t)
		started := r.started(t)

		_, err := r.svc.Block(t.Context(), started.Run(), reason, "")
		require.NoError(t, err)
		r.svc.Wait()

		stored := r.stored(t, started.ID())
		require.Equal(t, "Blocked: the API key is missing", stored.Blocker(), reason)
		require.False(t, domain.StoppedByEngine(stored.Blocker()))
	}
}

func TestRunBreakerTripped_AStopBlocksTheTaskWithTheReasonAndStopsTheRun(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	trip := domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Bash", Count: 8, Detail: "repeated the same call 8 times"}

	r.svc.RunBreakerTripped(started.Run(), trip)
	r.svc.Wait()

	stored := r.stored(t, started.ID())
	require.True(t, stored.Blocked())
	require.Equal(t, "Stopped: repeated the same call 8 times", stored.Blocker())
	require.Equal(t, []domain.RunID{started.Run()}, r.runs.stopped)
	require.Equal(t, 1, stored.Attempts(), "the attempt of the run stays counted")
}

func TestRunBreakerTripped_ARunThatIsNoTaskRunChangesNothing(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	r.svc.RunBreakerTripped("00000000-0000-4000-8000-0000000000aa", domain.BreakerTrip{Action: domain.BreakerStop, Detail: "x"})
	r.svc.RunBreakerTripped("00000000-0000-4000-8000-0000000000aa", domain.BreakerTrip{Action: domain.BreakerFreeze})
	r.svc.Wait()

	require.Equal(t, started, r.stored(t, started.ID()))
	require.Empty(t, r.runs.stopped)
}

func TestRunBreakerTripped_ASteerChangesNothing(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	r.svc.RunBreakerTripped(started.Run(), domain.BreakerTrip{Action: domain.BreakerSteer})
	r.svc.Wait()

	require.Equal(t, started, r.stored(t, started.ID()))
	require.Empty(t, r.runs.stopped)
}

func TestNote_IsRecordedOnTheTaskAndChangesNothing(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	require.NoError(t, r.svc.Note(t.Context(), started.Run(), "  halfway there  "))

	require.Equal(t, started, r.stored(t, started.ID()))
	require.Contains(t, r.eventNames(t), "task.noted")
	require.ErrorIs(t, r.svc.Note(t.Context(), started.Run(), " "), domain.ErrInvalid)
}

func TestRunEnded_ReleasesTheTaskWithTheReasonAndClosesTheToolsOfThatRun(t *testing.T) {
	cases := map[domain.Outcome]domain.ReleaseReason{
		domain.OutcomeStopped:    domain.ReleaseRunStopped,
		domain.OutcomeAuthFailed: domain.ReleaseRunFailed,
	}
	for outcome, reason := range cases {
		t.Run(string(outcome), func(t *testing.T) {
			r := newRig(t)
			started := r.started(t)

			r.svc.RunEnded(started.Run(), outcome)
			r.svc.Wait()

			stored := r.stored(t, started.ID())
			require.Equal(t, domain.TaskStateReady, stored.State())
			require.Empty(t, stored.Run())
			require.Equal(t, []domain.RunID{started.Run()}, r.runs.closed)
			entries, _ := r.store.After(t.Context(), 0, 100)
			released := entries[len(entries)-1].Event.(domain.TaskReleased)
			require.Equal(t, reason, released.Reason)
		})
	}
}

func TestRunEnded_AfterAHandOffTheTaskIsLeftWhereItIs(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	_, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})
	require.NoError(t, err)
	r.svc.Wait()

	r.svc.RunEnded(started.Run(), domain.OutcomeStopped)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateVerifying, r.stored(t, started.ID()).State())
	require.NotContains(t, r.eventNames(t), "task.released")
}

func TestRunEnded_ARunOfNoTaskIsIgnoredButItsToolsAreStillClosed(t *testing.T) {
	r := newRig(t)

	r.svc.RunEnded("00000000-0000-4000-8000-0000000000ff", domain.OutcomeStopped)
	r.svc.Wait()

	require.Equal(t, []domain.RunID{"00000000-0000-4000-8000-0000000000ff"}, r.runs.closed)
}

func settledAfterFailure(t *testing.T, r *rig, started domain.Task) domain.Task {
	t.Helper()
	submitted, _, err := started.Submit(started.Run(), r.source.head, checklist(), at)
	require.NoError(t, err)
	build, _ := domain.ParseGateID("guard")
	receipt, err := domain.NewReceipt(started.ID(), build, r.source.head, domain.VerdictFail, nil, at, at)
	require.NoError(t, err)
	changes, _, err := submitted.Settle(r.profile, []domain.Receipt{receipt}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), changes))
	return changes
}

func TestSettled_ChangesRequestedSendsTheTaskBackToTheSamePersonaInANewRun(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	changes := settledAfterFailure(t, r, started)

	r.svc.Settled(t.Context(), changes)
	r.svc.Wait()

	require.Equal(t, 2, r.runs.startCount())
	second := r.runs.started[1]
	require.Equal(t, domain.PersonaID("erlich"), second.Persona.ID())
	require.NotEqual(t, r.runs.started[0].RunID, second.RunID)
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
}

func TestSettled_AfterAFailedReviewTheNextPromptShowsTheFindingsAndTheCategoryResults(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	changes := settledAfterFailure(t, r, started)
	verdict, err := domain.ParseVerdict(domain.VerdictInput{
		Verdict:    "changes_requested",
		Categories: []domain.CategoryInput{{Category: "correctness", Result: "fail", Evidence: []domain.CitationInput{{Path: "api.go", Line: 7, Quote: "i < n"}}}},
		Findings:   []domain.FindingInput{{Severity: "major", Category: "correctness", Path: "api.go", Line: 7, Text: "off by one at the last item", Fix: "use <="}},
	}, []string{"correctness", "tests"})
	require.NoError(t, err)
	gateID, _ := domain.ParseGateID("review")
	receipt, err := domain.NewReviewReceipt(started.ID(), gateID, r.source.head, verdict, at, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))

	r.svc.Settled(t.Context(), changes)
	r.svc.Wait()

	prompt := r.runs.started[1].Prompt
	for _, want := range []string{"check review: the reviewer asked for changes", "Category results: correctness fail", "[major] correctness, api.go:7: off by one at the last item", "Suggested fix: use <="} {
		require.Contains(t, prompt, want)
	}
}

func TestSettled_AfterTheLastAttemptTheOwnerDecides(t *testing.T) {
	r := newRig(t)
	r.svc.WithSettings(work.Settings{MaxAttempts: 1})
	started := r.started(t)
	changes := settledAfterFailure(t, r, started)

	r.svc.Settled(t.Context(), changes)
	r.svc.Wait()

	require.Equal(t, 1, r.runs.startCount())
	require.Equal(t, domain.TaskStateChangesRequested, r.stored(t, started.ID()).State())
}

func TestSettled_AVerifiedTaskIsNotRestarted(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	submitted, _, _ := started.Submit(started.Run(), r.source.head, checklist(), at)
	var receipts []domain.Receipt
	for _, g := range r.profile.Gates() {
		rec, _ := domain.NewReceipt(started.ID(), g.ID(), r.source.head, domain.VerdictPass, nil, at, at)
		receipts = append(receipts, rec)
	}
	verified, _, err := submitted.Settle(r.profile, receipts, at)
	require.NoError(t, err)

	r.svc.Settled(t.Context(), verified)
	r.svc.Wait()

	require.Equal(t, 1, r.runs.startCount())
}

func TestResumeAndStop_ActOnTheRunOfAnActiveTaskOnly(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	_, err := r.svc.Resume(t.Context(), started.ID().String())
	require.NoError(t, err)
	_, err = r.svc.Stop(t.Context(), started.ID().String())
	require.NoError(t, err)

	require.Equal(t, []domain.RunID{started.Run()}, r.runs.resumed)
	require.Equal(t, []domain.RunID{started.Run()}, r.runs.stopped)
	ready := r.readyTaskAgain(t)
	_, err = r.svc.Resume(t.Context(), ready.ID().String())
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Stop(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func (r *rig) readyTaskAgain(t *testing.T) domain.Task {
	t.Helper()
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "Another", Objective: "o", Criteria: []string{"c"}})
	created, _ := domain.CreateTask(id, r.project.ID(), contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), ready))
	return ready
}

func TestContext_GivesAResumedRunTheRegularSessionItsToolsAndItsPlaceAndNothingToOtherRuns(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	author, err := r.store.Get(t.Context(), "erlich")
	require.NoError(t, err)

	got, ok, err := r.svc.Context(t.Context(), started.Run())
	require.NoError(t, err)
	require.True(t, ok)
	want := work.TaskRunOf(run.GatewayAccess{MCPConfig: `{"mcpServers":{}}`, Env: []string{"SCV_MCP_TOKEN=00000000"}}, work.PlaceOf(started, r.project), author, []domain.RunID{started.Run()})
	require.Equal(t, want, got, "one definition for the start and the resume")
	require.True(t, got.Regular)

	_, ok, err = r.svc.Context(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.NoError(t, err)
	require.False(t, ok)

	r.runs.openErr = errors.New("gateway down")
	_, _, err = r.svc.Context(t.Context(), started.Run())
	require.ErrorContains(t, err, "gateway down")
}

func TestRecover_ReleasesTasksWhoseRunEndedOrVanishedAndKeepsTheOnesThatCanBeResumed(t *testing.T) {
	r := newRig(t)
	ended := r.started(t)
	r.runs.states[ended.Run()] = "ended"
	second := r.readyTaskAgain(t)
	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: second.ID().String(), PersonaID: "jared"})
	require.NoError(t, err)
	secondActive := r.stored(t, second.ID())
	r.runs.states[secondActive.Run()] = "interrupted"

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, domain.TaskStateReady, r.stored(t, ended.ID()).State())
	require.Equal(t, domain.TaskStateActive, r.stored(t, second.ID()).State())
	third := r.readyTaskAgainWithID(t, "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a78")
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: third.ID().String(), PersonaID: "richard"})
	require.NoError(t, err)
	delete(r.runs.states, r.stored(t, third.ID()).Run())
	require.NoError(t, r.svc.Recover(t.Context()))
	require.Equal(t, domain.TaskStateReady, r.stored(t, third.ID()).State(), "a run nobody knows is gone")
}

func (r *rig) readyTaskAgainWithID(t *testing.T, id string) domain.Task {
	t.Helper()
	taskID, _ := domain.ParseTaskID(id)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "More", Objective: "o", Criteria: []string{"c"}})
	created, _ := domain.CreateTask(taskID, r.project.ID(), contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), ready))
	return ready
}

type refusesCancelledUpdates struct{ *memory.Store }

func (s refusesCancelledUpdates) UpdateTask(ctx context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error) {
	if err := ctx.Err(); err != nil {
		return domain.Task{}, err
	}
	return s.Store.UpdateTask(ctx, id, change)
}

func TestAgentCalls_ACancelledRequestStillRecordsWhatTheAgentHandedIn(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	strict := work.New(refusesCancelledUpdates{r.store}, r.source, r.runs, &counterEnv{}).AfterSubmit(func(id domain.TaskID) { r.queued <- id })
	t.Cleanup(strict.Drain)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	require.NoError(t, strict.Note(cancelled, started.Run(), "still recorded"))
	_, err := strict.Block(cancelled, started.Run(), "stuck", "")
	require.NoError(t, err)
	require.Contains(t, r.eventNames(t), "task.noted")
	require.Contains(t, r.eventNames(t), "task.blocked")
}

func TestAgentCalls_ASubmissionFromACancelledRequestIsStillRecorded(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	strict := work.New(refusesCancelledUpdates{r.store}, r.source, r.runs, &counterEnv{}).AfterSubmit(func(id domain.TaskID) { r.queued <- id })
	t.Cleanup(strict.Drain)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := strict.Submit(cancelled, started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerifying, r.stored(t, started.ID()).State())
}

func TestStop_ARunThatIsNotLiveStillReleasesTheTaskSoItIsNeverStuckActive(t *testing.T) {
	r := newRig(t)
	started := r.started(t)

	_, err := r.svc.Stop(t.Context(), started.ID().String())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateReady, r.stored(t, started.ID()).State())
	require.Contains(t, r.eventNames(t), "task.released")
	require.Contains(t, r.runs.closed, started.Run())
}

func (r *rig) withNotesFolder(t *testing.T, changes domain.FolderChanges) {
	t.Helper()
	notes, err := domain.ParseRepository("/home/me/notes")
	require.NoError(t, err)
	_, err = r.store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.AddRoot(domain.NewFolderRoot("notes", notes), at)
	})
	require.NoError(t, err)
	r.source.pin = domain.NewPin(append(r.source.pin.Bases(), domain.RootCommit{Root: "notes", Commit: r.source.pin.Bases()[0].Commit}))
	r.source.folders = map[domain.RootID]domain.RootSubject{"notes": {Root: "notes", Changes: changes}}
}

func (r *rig) notes(t *testing.T, id domain.TaskID) []string {
	t.Helper()
	history, err := task.WholeHistory(t.Context(), r.store, id)
	require.NoError(t, err)
	var notes []string
	for _, e := range history {
		if noted, ok := e.(domain.TaskNoted); ok {
			notes = append(notes, noted.Text)
		}
	}
	return notes
}

func TestStopAndBlock_ATaskWithAFolderRootNotesWhatItLeftChangedInPlaceBeforeItLetsGo(t *testing.T) {
	r := newRig(t)
	r.withNotesFolder(t, domain.FolderChanges{Added: []string{"a.md", "b.md"}, Changed: []string{"plan.md"}, Left: 4})
	started := r.started(t)

	_, err := r.svc.Stop(t.Context(), started.ID().String())
	require.NoError(t, err)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: started.ID().String(), PersonaID: "erlich"})
	require.NoError(t, err)
	_, err = r.svc.Block(t.Context(), r.stored(t, started.ID()).Run(), "the plan is unclear", "")
	require.NoError(t, err)

	left := "Left changed in place and not handed in: notes (7 files: changed plan.md, added a.md, b.md, and 4 more)."
	require.Equal(t, []string{left, left}, r.notes(t, started.ID()), "once at the stop and once at the block")
	r.source.folders = nil
	unchanged := r.readyTaskAgain(t)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: unchanged.ID().String(), PersonaID: "erlich"})
	require.NoError(t, err)
	_, err = r.svc.Stop(t.Context(), unchanged.ID().String())
	require.NoError(t, err)
	require.Empty(t, r.notes(t, unchanged.ID()), "nothing changed in place, so nothing is noted")
}

func TestStart_ARunThatCannotStartYetIsRefusedBeforeAnythingIsPreparedOrAnAttemptIsSpent(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.runs.canStartErr = errors.New("2 runs are already live")

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.ErrorContains(t, err, "already live")
	require.Empty(t, r.source.prepared)
	stored := r.stored(t, ready.ID())
	require.Equal(t, domain.TaskStateReady, stored.State())
	require.Zero(t, stored.Attempts())
}

func TestSettled_AFullLaneLeavesTheTaskWaitingAndTheNextRunToEndStartsItAgain(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	changes := settledAfterFailure(t, r, started)
	r.runs.canStartErr = errors.New("2 runs are already live")

	r.svc.Settled(t.Context(), changes)
	r.svc.Wait()

	waiting := r.stored(t, started.ID())
	require.Equal(t, domain.TaskStateChangesRequested, waiting.State())
	require.Equal(t, started.Attempts(), waiting.Attempts(), "a try that never started is not an attempt")
	r.runs.mu.Lock()
	r.runs.canStartErr = nil
	r.runs.mu.Unlock()

	r.svc.RunEnded("00000000-0000-4000-8000-0000000000aa", domain.OutcomeStopped)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
	require.Equal(t, 2, r.runs.startCount())
}

func TestRecover_LeavesATaskAloneWhileItsRunIsStarting(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.runs.startHook = func() { require.NoError(t, r.svc.Recover(t.Context())) }

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "dinesh"})

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateActive, r.stored(t, ready.ID()).State())
}

func TestRecover_StartsTheTasksThatWereWaitingForAnotherTryWhenTheEngineStopped(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	settledAfterFailure(t, r, started)

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
	require.Equal(t, 2, r.runs.startCount())
}

func TestRecover_ATaskThatUsedItsLastAttemptIsNotStartedAgain(t *testing.T) {
	r := newRig(t)
	r.svc.WithSettings(work.Settings{MaxAttempts: 1})
	started := r.started(t)
	settledAfterFailure(t, r, started)

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, domain.TaskStateChangesRequested, r.stored(t, started.ID()).State())
	require.Equal(t, 1, r.runs.startCount())
}

func TestStart_ATaskOfAGoalIsPreparedAndLentFoldersAgainstItsGoalAndAStandaloneOneAgainstNone(t *testing.T) {
	r := newRig(t)
	standalone := r.readyTask(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), created))

	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: standalone.ID().String(), PersonaID: "erlich"})
	require.NoError(t, err)
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: id.String(), PersonaID: "jared"})
	require.NoError(t, err)

	require.Equal(t, []domain.GoalID{"", goalID}, r.source.goals)
}

func (r *rig) goalTaskSentBack(t *testing.T) domain.Task {
	t.Helper()
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"a", "b"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), created))
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: id.String(), PersonaID: "dinesh"})
	require.NoError(t, err)
	return settledAfterFailure(t, r, r.stored(t, id))
}

func TestSettled_ASentBackGoalTaskBelongsToTheSchedulerAndAStandaloneOneStillRestarts(t *testing.T) {
	r := newRig(t)
	goalTask := r.goalTaskSentBack(t)
	standalone := settledAfterFailure(t, r, r.started(t))

	r.svc.Settled(t.Context(), goalTask)
	r.svc.Settled(t.Context(), standalone)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateChangesRequested, r.stored(t, goalTask.ID()).State(), "the scheduler decides when a goal task goes back")
	require.Equal(t, domain.TaskStateActive, r.stored(t, standalone.ID()).State(), "a standalone task behaves as in M1")
}

func TestRestartWaiting_ALaneThatOpensOrARunThatEndsNeverRestartsAGoalTaskButRestartsAStandaloneOne(t *testing.T) {
	r := newRig(t)
	goalTask := r.goalTaskSentBack(t)
	standalone := settledAfterFailure(t, r, r.started(t))

	r.svc.LaneOpened()
	r.svc.RunEnded("00000000-0000-4000-8000-0000000000aa", domain.OutcomeStopped)
	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	require.Equal(t, domain.TaskStateChangesRequested, r.stored(t, goalTask.ID()).State())
	require.Equal(t, domain.TaskStateActive, r.stored(t, standalone.ID()).State())
}

func TestStart_TwoStartsOfOneTaskAtOnceMakeOneRunAndTheOtherIsRefusedWithoutPreparingAnything(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	entered, release := make(chan struct{}, 1), make(chan struct{})
	r.source.prepareHook = func() {
		entered <- struct{}{}
		<-release
	}
	first := make(chan error, 1)
	go func() {
		_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "dinesh"})
		first <- err
	}()
	<-entered

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "carla"})
	close(release)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "already being started")
	require.NoError(t, <-first)
	require.Equal(t, 1, r.runs.startCount())
	require.Len(t, r.source.prepared, 1)
}

func TestStart_ManyStartsAndLaneOpeningsAtOnceStartAGoalTaskExactlyOnce(t *testing.T) {
	r := newRig(t)
	goalTask := r.goalTaskSentBack(t)
	before := r.runs.startCount()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, _ = r.svc.Start(t.Context(), work.StartInput{TaskID: goalTask.ID().String(), PersonaID: "dinesh"})
		})
		wg.Go(r.svc.LaneOpened)
	}
	wg.Wait()
	r.svc.Wait()

	require.Equal(t, before+1, r.runs.startCount())
	require.Equal(t, goalTask.Attempts()+1, r.stored(t, goalTask.ID()).Attempts())
}

func TestRunEnded_TheAfterHookRunsOnlyOnceTheTaskIsReleased(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	var stateWhenHookRan domain.TaskState
	r.svc.AfterRunEnded(func() { stateWhenHookRan = r.stored(t, started.ID()).State() })

	r.svc.RunEnded(started.Run(), domain.OutcomeStartFailed)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateReady, stateWhenHookRan)
}

func (r *rig) activeGoalTask(t *testing.T) domain.Task {
	t.Helper()
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"a"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), created))
	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: id.String(), PersonaID: "dinesh"})
	require.NoError(t, err)
	return r.stored(t, id)
}

func TestStop_AGoalTaskIsDeferredSoTheSchedulerDoesNotStartItAgainAndAStandaloneOneGoesBackToReady(t *testing.T) {
	r := newRig(t)
	goalTask := r.activeGoalTask(t)

	_, err := r.svc.Stop(t.Context(), goalTask.ID().String())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDeferred, r.stored(t, goalTask.ID()).State())
	require.Equal(t, []string{"task.released", "task.deferred"}, r.eventNames(t)[len(r.eventNames(t))-2:])
	standalone := r.started(t)
	_, err = r.svc.Stop(t.Context(), standalone.ID().String())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateReady, r.stored(t, standalone.ID()).State())
}

func TestStop_AGoalTaskWhoseRunEndsBeforeTheStopReturnsIsStillDeferredAndNeverSeenReadyByTheScheduler(t *testing.T) {
	r := newRig(t)
	goalTask := r.activeGoalTask(t)
	readyEvents := make(chan struct{}, 1)
	r.runs.stopHook = func(id domain.RunID) {
		r.svc.RunEnded(id, domain.OutcomeStopped)
		r.svc.Wait()
		if r.stored(t, goalTask.ID()).State() == domain.TaskStateReady {
			readyEvents <- struct{}{}
		}
	}

	_, err := r.svc.Stop(t.Context(), goalTask.ID().String())

	require.NoError(t, err)
	require.Empty(t, readyEvents, "the task must never be ready while the owner's stop is in progress")
	require.Equal(t, domain.TaskStateDeferred, r.stored(t, goalTask.ID()).State())
}

func TestRunEnded_AGoalTaskWhoseRunEndsWithoutTheOwnersStopStaysReadyForTheSchedulerToRestart(t *testing.T) {
	r := newRig(t)
	goalTask := r.activeGoalTask(t)

	r.svc.RunEnded(goalTask.Run(), domain.OutcomeStartFailed)
	r.svc.Wait()

	require.Equal(t, domain.TaskStateReady, r.stored(t, goalTask.ID()).State())
}

func TestStart_AStartThatNeverGotARunSpendsNoAttemptWhateverRefusedIt(t *testing.T) {
	for name, refusal := range map[string]error{
		"a paused lane":               run.ErrLanePaused,
		"a busy run":                  run.ErrRunBusy,
		"a cancelled wait for a slot": context.Canceled,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			ready := r.readyTask(t)
			r.runs.startErr = refusal

			for range 3 {
				_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})
				require.ErrorIs(t, err, refusal)
			}

			stored := r.stored(t, ready.ID())
			require.Zero(t, stored.Attempts(), "no run ever started, the task still has all %d attempts", r.svc.MaxAttempts())
			require.Equal(t, domain.TaskStateReady, stored.State())
			r.runs.startErr = nil
			_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})
			require.NoError(t, err)
			require.Equal(t, 1, r.stored(t, ready.ID()).Attempts())
		})
	}
}

func TestStart_ARefusedRestartOfASentBackTaskKeepsTheAttemptsOfTheRunsThatReallyRan(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	_, err := r.store.UpdateTask(t.Context(), started.ID(), func(tk domain.Task) (domain.Task, []domain.Event, error) {
		return tk.Release(tk.Run(), domain.ReleaseRunFailed, at)
	})
	require.NoError(t, err)
	r.runs.startErr = run.ErrLanePaused

	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: started.ID().String(), PersonaID: "erlich"})

	require.ErrorIs(t, err, run.ErrLanePaused)
	require.Equal(t, 1, r.stored(t, started.ID()).Attempts())
}

func TestStop_ARunThatTheRunServiceDoesNotKnowYetBecauseItIsStillStartingStillReleasesAndDefersTheGoalTask(t *testing.T) {
	for name, stillStarting := range map[string]error{
		"not found yet": domain.ErrNotFound,
		"being started": run.ErrRunBusy,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			goalTask := r.activeGoalTask(t)
			r.runs.stopErr = fmt.Errorf("%w: run %s", stillStarting, goalTask.Run())

			_, err := r.svc.Stop(t.Context(), goalTask.ID().String())

			require.NoError(t, err)
			require.Equal(t, domain.TaskStateDeferred, r.stored(t, goalTask.ID()).State())
			require.Empty(t, r.stored(t, goalTask.ID()).Run())
		})
	}
}

func TestStop_ARunThatComesUpWhileItsTaskIsBeingReleasedIsStoppedToo(t *testing.T) {
	r := newRig(t)
	goalTask := r.activeGoalTask(t)
	r.runs.stopErr = run.ErrRunBusy
	var states []domain.TaskState
	r.runs.stopHook = func(domain.RunID) { states = append(states, r.stored(t, goalTask.ID()).State()) }

	_, err := r.svc.Stop(t.Context(), goalTask.ID().String())

	require.NoError(t, err)
	require.Equal(t, []domain.RunID{goalTask.Run(), goalTask.Run()}, r.runs.stopped)
	require.Equal(t, []domain.TaskState{domain.TaskStateActive, domain.TaskStateDeferred}, states, "the second stop comes after the release, so a start that saw the task active is caught")
}

func TestStop_AnotherFailureToStopTheRunIsStillAnErrorAndTheTaskStaysActive(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	r.runs.stopErr = errors.New("the process would not die")

	_, err := r.svc.Stop(t.Context(), started.ID().String())

	require.ErrorContains(t, err, "would not die")
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
}

func TestStart_ARunThatComesUpAfterItsTaskWasStoppedMeanwhileIsStoppedAndTheStartIsAnError(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.runs.startHook = func() {
		_, err := r.svc.Stop(context.Background(), ready.ID().String())
		require.NoError(t, err)
	}

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "while its run was starting")
	require.Equal(t, domain.TaskStateReady, r.stored(t, ready.ID()).State(), "the stop released the task, nothing runs for it")
	r.runs.mu.Lock()
	defer r.runs.mu.Unlock()
	require.Contains(t, r.runs.stopped, r.runs.started[0].RunID, "the run that came up late is stopped")
}

func TestStart_ARunThatComesUpAfterItsTaskWasCancelledIsStopped(t *testing.T) {
	r := newRig(t)
	ready := r.readyTask(t)
	r.runs.startHook = func() {
		_, err := r.store.UpdateTask(context.Background(), ready.ID(), func(tk domain.Task) (domain.Task, []domain.Event, error) {
			released, _, err := tk.Release(tk.Run(), domain.ReleaseRunStopped, at)
			if err != nil {
				return tk, nil, err
			}
			return released.Cancel(at)
		})
		require.NoError(t, err)
	}

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: ready.ID().String(), PersonaID: "erlich"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, domain.TaskStateCancelled, r.stored(t, ready.ID()).State())
	r.runs.mu.Lock()
	defer r.runs.mu.Unlock()
	require.Contains(t, r.runs.stopped, r.runs.started[0].RunID)
}

func (r *rig) saveRunningGoal(t *testing.T, goal domain.Goal, events []domain.Event) {
	t.Helper()
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "one", Items: []domain.PlanItemInput{{
		Key: "part", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"c"}},
		Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}}})
	require.NoError(t, err)
	proposed, more, err := goal.Propose(plan, at)
	require.NoError(t, err)
	approved, again, err := proposed.Approve([]domain.TaskID{"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77"}, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveGoal(t.Context(), goal, events...))
	_, err = r.store.UpdateGoal(t.Context(), goal.ID(), func(domain.Goal) (domain.Goal, []domain.Event, error) {
		return approved, append(more, again...), nil
	})
	require.NoError(t, err)
}

func TestStart_ATaskOfAGoalThatIsNotInItsApprovedPlanIsRefusedWhileOneInThePlanStarts(t *testing.T) {
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"c"}})
	inPlan, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	orphan, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a78")
	for _, id := range []domain.TaskID{inPlan, orphan} {
		created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
		require.NoError(t, err)
		require.NoError(t, r.store.SaveTask(t.Context(), created))
	}

	_, err := r.svc.Start(t.Context(), work.StartInput{TaskID: orphan.String(), PersonaID: "dinesh"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Zero(t, r.runs.startCount())
	require.Zero(t, r.stored(t, orphan).Attempts())

	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: inPlan.String(), PersonaID: "jared"})

	require.NoError(t, err)
	require.Equal(t, 1, r.runs.startCount())
}

func TestStart_ATaskOfAGoalThatIsNoLongerRunningIsNeverStartedSoACancelledGoalCannotGetANewRun(t *testing.T) {
	r := newRig(t)
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	brief, _ := domain.ParseBrief("Add a thing")
	root, _ := domain.ParseGitHash(commitB)
	goal, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: r.project.Home().ID(), Commit: root}}, at)
	r.saveRunningGoal(t, goal, events)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	contract, _ := domain.ParseContract(domain.ContractInput{Title: "Part", Objective: "o", Criteria: []string{"c"}})
	created, _, err := domain.CreateGoalTask(id, r.project.ID(), goalID, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), created))
	_, err = r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)

	_, err = r.svc.Start(t.Context(), work.StartInput{TaskID: id.String(), PersonaID: "dinesh"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Zero(t, r.runs.startCount())
	require.Zero(t, r.stored(t, id).Attempts())
}

func TestSettled_AfterDrainStartsNothingSoAShutdownNeverRacesItsOwnWaitGroup(t *testing.T) {
	r := newRig(t)
	started := r.started(t)
	changes := settledAfterFailure(t, r, started)

	r.svc.Drain()
	r.svc.Settled(t.Context(), changes)
	r.svc.LaneOpened()
	r.svc.Wait()

	require.Equal(t, 1, r.runs.startCount(), "no run started after the drain began")
}

func TestTaskRunOf_IsARegularSessionWithTheSharedAreaTheBackupAndTheAuthorInTheEnvironment(t *testing.T) {
	name, _ := domain.ParseName("Dinesh")
	author := domain.NewPersona("dinesh", name, domain.RoleBuilder)
	place := work.Place{Worktree: "/r/.scv/worktrees/t", Shared: "/r/.scv/shared", Backup: "/r/.scv/backup/t"}
	access := run.GatewayAccess{MCPConfig: `{"mcpServers":{}}`, Env: []string{"SCV_MCP_TOKEN=abc"}, Tools: []string{"mcp__scv__work_submit"}}

	got := work.TaskRunOf(access, place, author, nil)

	require.True(t, got.Regular)
	require.Equal(t, `{"mcpServers":{}}`, got.MCPConfig)
	require.Equal(t, []string{"mcp__scv__work_submit"}, got.Gateway)
	require.Equal(t, []string{"/r/.scv/shared"}, got.AddDirs)
	require.Equal(t, []string{
		"SCV_MCP_TOKEN=abc", "SCV_SHARED=/r/.scv/shared", "SCV_BACKUP=/r/.scv/backup/t",
		"GIT_AUTHOR_NAME=Dinesh", "GIT_AUTHOR_EMAIL=dinesh@scv.local", "GIT_COMMITTER_NAME=Dinesh", "GIT_COMMITTER_EMAIL=dinesh@scv.local",
	}, got.Env)
	require.Equal(t, []string{"SCV_MCP_TOKEN=abc"}, access.Env, "the gateway's own environment is not changed")
}
