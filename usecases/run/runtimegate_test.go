package run_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type fakeGate struct {
	mu       sync.Mutex
	reason   string
	suspects int
}

func (g *fakeGate) Refusal() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.reason
}

func (g *fakeGate) Suspect() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.suspects++
}

func (g *fakeGate) set(reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reason = reason
}

func (g *fakeGate) suspected() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.suspects
}

func gatedRig(t *testing.T, reason string) (*rig, *fakeGate) {
	t.Helper()
	r := newRig(t)
	gate := &fakeGate{reason: reason}
	r.svc.WithProvider(domain.RuntimeClaude, run.Provider{Gate: gate, Capabilities: run.Capabilities{Subagents: true, Compaction: true}})
	return r, gate
}

func requireUnusable(t *testing.T, err error, reason string) {
	t.Helper()
	require.ErrorIs(t, err, run.ErrRuntimeUnusable)
	require.ErrorIs(t, err, run.ErrLanePaused, "every caller that waits for the lane waits for this too")
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Contains(t, err.Error(), reason)
}

func TestRuntimeGate_ARefusedStartNeverReachesTheRuntimeNorSavesARun(t *testing.T) {
	r, _ := gatedRig(t, "Claude Code was not found")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	requireUnusable(t, err, "Claude Code was not found")
	require.Empty(t, r.rt.calls)
	snapshot, err := r.store.Runs(t.Context())
	require.NoError(t, err)
	require.Empty(t, snapshot.Runs)
}

func TestRuntimeGate_EveryDoorRefusesTheSameWay(t *testing.T) {
	r, _ := gatedRig(t, "Claude Code is not signed in")
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "jared", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))

	_, start := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})
	_, startIn := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", PersonaID: "dinesh", Workspace: "/data/ws/task", Prompt: "task"})
	_, resume := r.svc.Resume(t.Context(), interrupted.ID().String())
	canStart := r.svc.CanStart("gilfoyle")

	for _, err := range []error{start, startIn, resume, canStart} {
		requireUnusable(t, err, "Claude Code is not signed in")
	}
	require.Empty(t, r.rt.calls)
	require.Equal(t, "interrupted", r.view(t, interrupted.ID().String()).State, "a refused resume leaves the run as it was")
}

func TestRuntimeGate_ARefusalLeavesThePersonaFreeAndTheNextStartWorksOnceTheGateOpens(t *testing.T) {
	r, gate := gatedRig(t, "Claude Code 2.1.331 is older than 2.1.332")
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})
	requireUnusable(t, err, "older")

	gate.set("")
	view, session := r.start(t, "erlich", "hello again")

	require.Equal(t, "erlich", view.PersonaID)
	require.NotNil(t, session)
	require.Equal(t, []string{"start"}, r.rt.calls)
}

func TestRuntimeGate_TheLaneAndTheGateAreSeparateReasons(t *testing.T) {
	r, gate := gatedRig(t, "")
	r.svc.HoldLane()

	err := r.svc.CanStart("erlich")
	require.ErrorIs(t, err, run.ErrLanePaused)
	require.NotErrorIs(t, err, run.ErrRuntimeUnusable)

	gate.set("Claude Code was not found")
	requireUnusable(t, r.svc.CanStart("erlich"), "Claude Code was not found")
	require.Equal(t, run.LaneOwner, r.svc.Lane().Reason, "the gate does not touch the lane view")
}

func TestRuntimeGate_ARunnerThatWillNotStartMakesTheGateLookAgain(t *testing.T) {
	r, gate := gatedRig(t, "")
	r.rt.startErr = run.ErrStartFailed

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	require.ErrorIs(t, err, run.ErrStartFailed)
	require.Equal(t, 1, gate.suspected())
}

func TestRuntimeGate_AResumeThatWillNotStartMakesTheGateLookAgain(t *testing.T) {
	r, gate := gatedRig(t, "")
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptProcessExit, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	r.rt.startErr = run.ErrStartFailed

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.ErrorIs(t, err, run.ErrStartFailed)
	require.Equal(t, 1, gate.suspected())
}

func TestRuntimeGate_AFailureThatIsNotTheCLIDoesNotMakeTheGateLookAgain(t *testing.T) {
	r, gate := gatedRig(t, "")
	r.rt.startErr = errors.New("the runtime failed in some other way")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	require.Error(t, err)
	require.NotErrorIs(t, err, run.ErrStartFailed)
	require.Zero(t, gate.suspected())
}

func TestRuntimeGate_ALoginFailureMakesTheGateLookAgain(t *testing.T) {
	r, gate := gatedRig(t, "")
	view, session := r.goLive(t, "erlich")

	session.emit(run.Status{Kind: run.StatusAuthFailed, Detail: "Not logged in"})

	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State != "live" })
	require.Equal(t, 1, gate.suspected())
}

func TestRuntimeGate_AWorkingGateChangesNothingAboutStarting(t *testing.T) {
	r, gate := gatedRig(t, "")

	view, _ := r.goLive(t, "erlich")

	require.Equal(t, "live", r.view(t, view.ID).State)
	require.Zero(t, gate.suspected())
}

func TestRuntimeGate_ACompactionIsRefusedAndRecordedAsFailedWithoutTheRuntime(t *testing.T) {
	b := startCompactingBuilder(t)
	gate := &fakeGate{reason: "Claude Code was not found"}
	b.svc.WithProvider(domain.RuntimeClaude, run.Provider{Gate: gate, Capabilities: run.Capabilities{Subagents: true, Compaction: true}})

	require.NoError(t, b.svc.Stop(t.Context(), b.runID.String()))

	require.Zero(t, b.compactions())
	history, err := b.store.RunHistory(t.Context(), b.runID, 0, 100)
	require.NoError(t, err)
	var failed []domain.RunCompacted
	for _, e := range history {
		if c, ok := e.Event.(domain.RunCompacted); ok {
			failed = append(failed, c)
		}
	}
	require.Len(t, failed, 1)
	require.Equal(t, domain.CompactionFailed, failed[0].Result)
	require.Contains(t, failed[0].Detail, "Claude Code was not found")
}
