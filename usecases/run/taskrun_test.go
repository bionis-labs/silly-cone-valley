package run_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeTaskRuns struct {
	mu       sync.Mutex
	known    map[domain.RunID]run.TaskRun
	failure  error
	lookedUp []domain.RunID
}

func (f *fakeTaskRuns) Context(_ context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookedUp = append(f.lookedUp, id)
	if f.failure != nil {
		return run.TaskRun{}, false, f.failure
	}
	task, ok := f.known[id]
	return task, ok, nil
}

type recordingObserver struct {
	mu     sync.Mutex
	ended  []domain.RunID
	how    []domain.Outcome
	opened int
	capped int
}

func (o *recordingObserver) CapChanged() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.capped++
}

func (o *recordingObserver) capsChanged() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.capped
}

func (o *recordingObserver) LaneOpened() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.opened++
}

func (o *recordingObserver) lanesOpened() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.opened
}

func (o *recordingObserver) RunEnded(id domain.RunID, outcome domain.Outcome) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ended = append(o.ended, id)
	o.how = append(o.how, outcome)
}

func (o *recordingObserver) snapshot() ([]domain.RunID, []domain.Outcome) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]domain.RunID(nil), o.ended...), append([]domain.Outcome(nil), o.how...)
}

const taskRunID = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"

func startRequest() run.StartInRequest {
	return run.StartInRequest{
		RunID: taskRunID, PersonaID: "erlich", Workspace: "/data/ws/task-1", Prompt: "do the task",
		Task: run.TaskRun{MCPConfig: `{"mcpServers":{}}`, Env: []string{"SCV_MCP_TOKEN=abc"}},
	}
}

func TestStartIn_RunsUnderTheGivenIdInTheGivenFolderWithItsTools(t *testing.T) {
	r := newRig(t)

	view, err := r.svc.StartIn(t.Context(), startRequest())

	require.NoError(t, err)
	require.Equal(t, taskRunID, view.ID)
	require.Equal(t, "/data/ws/task-1", view.Workspace)
	require.True(t, view.Confined)
	require.Empty(t, r.ws.created, "the folder belongs to the caller")
	session := r.rt.last()
	require.Equal(t, "/data/ws/task-1", session.spec.Dir)
	require.Equal(t, `{"mcpServers":{}}`, session.spec.MCPConfig)
	require.Contains(t, session.spec.Env, "SCV_MCP_TOKEN=abc")
	require.Equal(t, []string{"do the task"}, session.sentTexts())
}

func TestStartIn_ARunIdThatIsAlreadyLiveIsRefusedAndTheLiveRunKeepsRunning(t *testing.T) {
	r := newRig(t)
	_, err := r.svc.StartIn(t.Context(), startRequest())
	require.NoError(t, err)
	duplicate := startRequest()
	duplicate.PersonaID = "jared"

	_, err = r.svc.StartIn(t.Context(), duplicate)

	require.ErrorIs(t, err, run.ErrRunBusy)
	require.Len(t, r.rt.sessions, 1)
	live, held, err := r.svc.LiveOf(t.Context(), "erlich")
	require.NoError(t, err)
	require.True(t, held)
	require.Equal(t, taskRunID, live.ID)
	_, jaredHeld, err := r.svc.LiveOf(t.Context(), "jared")
	require.NoError(t, err)
	require.False(t, jaredHeld)
	require.NoError(t, r.svc.Stop(t.Context(), taskRunID))
}

func TestStartIn_AConfinedRunGetsTheToolsItsCallerListsAndNoneOtherwise(t *testing.T) {
	r := newRig(t)
	reviewer := startRequest()
	reviewer.Task.Tools = []string{"Read", "Grep", "Glob"}
	_, err := r.svc.StartIn(t.Context(), reviewer)
	require.NoError(t, err)
	restricted := r.rt.last().spec.Tools
	require.NoError(t, r.svc.Stop(t.Context(), taskRunID))

	builder := startRequest()
	builder.RunID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	_, err = r.svc.StartIn(t.Context(), builder)
	require.NoError(t, err)

	require.Equal(t, []string{"Read", "Grep", "Glob"}, restricted)
	require.Empty(t, r.rt.last().spec.Tools)
}

func TestStartIn_RefusesWhatCannotRun(t *testing.T) {
	r := newRig(t)
	cases := map[string]func(*run.StartInRequest){
		"bad run id":        func(in *run.StartInRequest) { in.RunID = "nope" },
		"relative folder":   func(in *run.StartInRequest) { in.Workspace = "ws/task-1" },
		"empty prompt":      func(in *run.StartInRequest) { in.Prompt = " " },
		"bad persona id":    func(in *run.StartInRequest) { in.PersonaID = "Not A Persona" },
		"unknown persona":   func(in *run.StartInRequest) { in.PersonaID = "nobody" },
		"unknown but valid": func(in *run.StartInRequest) { in.PersonaID = "zzz" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := startRequest()
			mutate(&in)

			_, err := r.svc.StartIn(t.Context(), in)

			require.Error(t, err)
		})
	}
	require.NotContains(t, r.rt.calls, "start")
}

func TestStartIn_APersonaThatIsBusyIsRefusedLikeAnyOtherStart(t *testing.T) {
	r := newRig(t)
	r.start(t, "erlich", "busy")

	_, err := r.svc.StartIn(t.Context(), startRequest())

	require.ErrorIs(t, err, run.ErrRunBusy)
}

func TestObserver_IsToldOnceWhenARunEndsAndNotWhenItIsOnlyInterrupted(t *testing.T) {
	r := newRig(t)
	observer := &recordingObserver{}
	r.svc.WithObserver(observer)
	view, session := r.goLive(t, "erlich")
	r.svc.WithTaskRuns(chatClaim(view.ID))
	session.crash(1)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	ended, _ := observer.snapshot()
	require.Empty(t, ended, "an interrupted run can be resumed, it has not ended")

	var resumeErr error
	eventually.Until(t, func() bool {
		_, resumeErr = r.svc.Resume(t.Context(), view.ID)
		return !errors.Is(resumeErr, run.ErrRunBusy)
	}, 5*time.Second, 5*time.Millisecond, "the interrupted run's actor lets go of its claim")
	require.NoError(t, resumeErr)
	require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "ended" })

	ended, how := observer.snapshot()
	require.Equal(t, []domain.RunID{domain.RunID(view.ID)}, ended)
	require.Equal(t, []domain.Outcome{domain.OutcomeStopped}, how)
}

type turnObserver struct {
	recordingObserver
	mu    sync.Mutex
	turns []domain.RunID
}

func (o *turnObserver) TurnCompleted(id domain.RunID) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.turns = append(o.turns, id)
}

func TestObserver_AnObserverThatAsksIsToldWhenATurnCompletesWellAndNotWhenItFailed(t *testing.T) {
	r := newRig(t)
	observer := &turnObserver{}
	r.svc.WithObserver(observer)
	view, session := r.goLive(t, "erlich")

	session.emit(run.TurnCompleted{IsError: true, TerminalReason: "error"})
	session.emit(run.TurnCompleted{TerminalReason: "completed"})

	eventually.Until(t, func() bool {
		observer.mu.Lock()
		defer observer.mu.Unlock()
		return len(observer.turns) == 1
	}, 5*time.Second, 5*time.Millisecond)
	observer.mu.Lock()
	require.Equal(t, []domain.RunID{domain.RunID(view.ID)}, observer.turns)
	observer.mu.Unlock()
}

type turnEndObserver struct {
	recordingObserver
	mu    sync.Mutex
	ended []domain.RunID
}

func (o *turnEndObserver) TurnEnded(id domain.RunID) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ended = append(o.ended, id)
}

func TestObserver_AnObserverOfTurnEndsIsToldOfEveryTurnThatEndsFailedOrNot(t *testing.T) {
	r := newRig(t)
	observer := &turnEndObserver{}
	r.svc.WithObserver(observer)
	view, session := r.goLive(t, "erlich")

	session.emit(run.TurnCompleted{IsError: true, TerminalReason: "aborted_tools"})
	session.emit(run.TurnCompleted{TerminalReason: "completed"})

	eventually.Until(t, func() bool {
		observer.mu.Lock()
		defer observer.mu.Unlock()
		return len(observer.ended) == 2
	}, 5*time.Second, 5*time.Millisecond)
	observer.mu.Lock()
	require.Equal(t, []domain.RunID{domain.RunID(view.ID), domain.RunID(view.ID)}, observer.ended)
	observer.mu.Unlock()
}

func TestResume_AskTheTaskRunsForTheToolsAndEnvironmentOfThatRun(t *testing.T) {
	r := newRig(t)
	interrupted := confinedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{
		interrupted.ID(): {MCPConfig: `{"mcpServers":{"scv":{}}}`, Env: []string{"SCV_MCP_TOKEN=fresh"}},
	}})

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.Equal(t, `{"mcpServers":{"scv":{}}}`, spec.MCPConfig)
	require.Contains(t, spec.Env, "SCV_MCP_TOKEN=fresh")
}

func TestResume_ARunThatIsNotATaskRunResumesWithoutTools(t *testing.T) {
	r := newRig(t)
	provider := &fakeTaskRuns{known: map[domain.RunID]run.TaskRun{}}
	r.svc.WithTaskRuns(provider)
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.NoError(t, err)
	require.Empty(t, r.rt.last().spec.MCPConfig)
	require.Equal(t, []domain.RunID{interrupted.ID()}, provider.lookedUp)
}

func TestResume_AFailingTaskLookupLeavesTheRunInterrupted(t *testing.T) {
	r := newRig(t)
	r.svc.WithTaskRuns(&fakeTaskRuns{failure: errors.New("database is locked")})
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.ErrorContains(t, err, "database is locked")
	require.NotContains(t, r.rt.calls, "start")
	require.Equal(t, "interrupted", r.view(t, interrupted.ID().String()).State)
}

func interruptedIn(t *testing.T, id, workspace string) domain.Run {
	t.Helper()
	snap := seededRun(t, id, "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	}).Snapshot()
	var err error
	snap.Workspace, err = domain.ParseWorkspace(workspace)
	require.NoError(t, err)
	snap.Confined = false
	restored, err := domain.RestoreRun(snap)
	require.NoError(t, err)
	return restored
}

func confinedIn(t *testing.T, id, workspace string) domain.Run {
	t.Helper()
	snap := interruptedIn(t, id, workspace).Snapshot()
	snap.Confined = true
	restored, err := domain.RestoreRun(snap)
	require.NoError(t, err)
	return restored
}

func TestResume_ARunNoServiceClaimsResumesWithNoToolsAtAll(t *testing.T) {
	r := newRig(t)
	provider := &fakeTaskRuns{known: map[domain.RunID]run.TaskRun{}}
	r.svc.WithTaskRuns(provider)
	stray := confinedIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/reviews/review-task-commit")
	require.NoError(t, r.store.SaveRun(t.Context(), stray))

	_, err := r.svc.Resume(t.Context(), stray.ID().String())

	require.NoError(t, err)
	spec := r.rt.last().spec
	require.NotNil(t, spec.Tools, "an empty list, not the default tools")
	require.Empty(t, spec.Tools)
	require.Empty(t, spec.MCPConfig)
}

func TestResume_ARunAServiceClaimsGetsWhatThatServiceSays(t *testing.T) {
	r := newRig(t)
	claimed := confinedIn(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "/data/ws/reviews/review-task-commit")
	require.NoError(t, r.store.SaveRun(t.Context(), claimed))
	r.svc.WithTaskRuns(&fakeTaskRuns{known: map[domain.RunID]run.TaskRun{claimed.ID(): {Tools: []string{"Read", "Grep", "Glob"}}}})

	_, err := r.svc.Resume(t.Context(), claimed.ID().String())

	require.NoError(t, err)
	require.Equal(t, []string{"Read", "Grep", "Glob"}, r.rt.last().spec.Tools)
}

type interruptObserver struct {
	recordingObserver
	mu      sync.Mutex
	reasons map[domain.RunID]domain.InterruptReason
}

func (o *interruptObserver) RunInterrupted(id domain.RunID, reason domain.InterruptReason) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.reasons == nil {
		o.reasons = map[domain.RunID]domain.InterruptReason{}
	}
	o.reasons[id] = reason
}

func TestObserver_AnObserverThatAsksIsToldWhenALiveRunLosesItsProcess(t *testing.T) {
	r := newRig(t)
	observer := &interruptObserver{}
	r.svc.WithObserver(observer)
	view, session := r.goLive(t, "erlich")

	session.crash(1)

	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	eventually.Until(t, func() bool {
		observer.mu.Lock()
		defer observer.mu.Unlock()
		return observer.reasons[domain.RunID(view.ID)] == domain.InterruptProcessExit
	}, 5*time.Second, 5*time.Millisecond)
}

func TestStartIn_ARunGivenItsOwnModelUsesItAndOneWithoutUsesTheDefault(t *testing.T) {
	r := newRig(t)
	strong := startRequest()
	strong.Task.Model = "opus"
	_, err := r.svc.StartIn(t.Context(), strong)
	require.NoError(t, err)
	chosen := r.rt.last().spec.Model
	require.NoError(t, r.svc.Stop(t.Context(), taskRunID))

	plain := startRequest()
	plain.RunID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	_, err = r.svc.StartIn(t.Context(), plain)
	require.NoError(t, err)

	require.Equal(t, "opus", chosen)
	require.Equal(t, "haiku", r.rt.last().spec.Model)
}
