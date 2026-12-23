package run_test

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type rig struct {
	svc        *run.Service
	store      *memory.Store
	rt         *fakeRuntime
	ws         *fakeWorkspaces
	workspaces run.Workspaces
	env        *manualEnv
	reads      *listCounter
}

func newRig(t *testing.T) *rig {
	t.Helper()
	return newRigWith(t, run.Settings{StartGap: time.Nanosecond})
}

func newRigWith(t *testing.T, settings run.Settings) *rig {
	t.Helper()
	fake := &fakeWorkspaces{}
	r := newRigOver(t, settings, fake)
	r.ws = fake
	return r
}

func newRigOver(t *testing.T, settings run.Settings, workspaces run.Workspaces) *rig {
	t.Helper()
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}
	r := &rig{store: store, rt: &fakeRuntime{}, workspaces: workspaces, env: newManualEnv()}
	settings.EngineRoot, settings.Home, settings.StopGrace = cmp.Or(settings.EngineRoot, "/data"), "/home/me", 2*time.Second
	r.reads = &listCounter{Repository: store}
	r.svc = run.New(r.reads, r.rt, workspaces, r.env).WithSettings(settings)
	t.Cleanup(func() {
		r.rt.mu.Lock()
		for _, s := range r.rt.sessions {
			s.crash(0)
		}
		r.rt.mu.Unlock()
		drained, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = r.svc.Drain(drained)
		r.svc.Wait()
	})
	return r
}

func startOwned(ctx context.Context, svc *run.Service, env *manualEnv, workspaces run.Workspaces, in run.StartInput) (run.RunView, error) {
	id := env.NewID()
	dir, err := workspaces.Create(ctx, id)
	if err != nil {
		return run.RunView{}, err
	}
	return svc.StartIn(ctx, run.StartInRequest{
		Owner: true, RunID: id, PersonaID: in.PersonaID, Workspace: dir, Prompt: in.Prompt, Expect: in.Expect,
		Task: run.TaskRun{Model: in.Model, Autocompact: in.Autocompact, Regular: true},
	})
}

func (r *rig) startOwned(ctx context.Context, in run.StartInput) (run.RunView, error) {
	return startOwned(ctx, r.svc, r.env, r.workspaces, in)
}

func (r *rig) start(t *testing.T, persona, prompt string) (run.RunView, *fakeSession) {
	t.Helper()
	view, err := r.startOwned(t.Context(), run.StartInput{PersonaID: persona, Prompt: prompt})
	require.NoError(t, err)
	return view, r.rt.last()
}

func (r *rig) goLive(t *testing.T, persona string) (run.RunView, *fakeSession) {
	t.Helper()
	view, s := r.start(t, persona, "hello")
	s.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" && v.TurnRunning })
	return view, s
}

func (r *rig) view(t *testing.T, id string) run.RunView {
	t.Helper()
	detail, err := r.svc.Detail(t.Context(), id, 0, 1)
	require.NoError(t, err)
	return detail.Run
}

func (r *rig) waitFor(t *testing.T, id string, ok func(run.RunView) bool) run.RunView {
	t.Helper()
	var got run.RunView
	eventually.Until(t, func() bool {
		detail, err := r.svc.Detail(t.Context(), id, 0, 1)
		if err != nil || !ok(detail.Run) {
			return false
		}
		got = detail.Run
		return true
	}, 5*time.Second, 5*time.Millisecond)
	return got
}

func (r *rig) history(t *testing.T, id string) []domain.Event {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	entries, err := r.store.RunHistory(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	events := make([]domain.Event, len(entries))
	for i, e := range entries {
		events[i] = e.Event
	}
	return events
}

func (r *rig) names(t *testing.T, id string) []string {
	t.Helper()
	var out []string
	for _, e := range r.history(t, id) {
		out = append(out, e.EventName())
	}
	return out
}

func (r *rig) waitForEvent(t *testing.T, id, name string) {
	t.Helper()
	eventually.Until(t, func() bool {
		for _, n := range r.names(t, id) {
			if n == name {
				return true
			}
		}
		return false
	}, 5*time.Second, 5*time.Millisecond)
}

func TestStart_CreatesTheRunStartsASessionAndSendsThePrompt(t *testing.T) {
	r := newRig(t)

	view, session := r.start(t, "erlich", "  fix the build  ")

	require.Equal(t, "starting", view.State)
	require.Equal(t, "erlich", view.PersonaID)
	require.Equal(t, "haiku", view.Model)
	require.Equal(t, "/data/ws/"+view.ID, view.Workspace)
	require.Equal(t, []string{view.ID}, r.ws.created)
	require.Equal(t, view.ID, session.spec.ID)
	require.Equal(t, "/data/ws/"+view.ID, session.spec.Dir)
	require.Empty(t, session.spec.Tools)
	require.NotNil(t, session.spec.Controller)
	require.Equal(t, []string{"fix the build"}, session.sentTexts())
	require.Equal(t, []string{"run.started", "run.message"}, r.names(t, view.ID))
}

func TestPump_TheFirstInitMakesTheRunLiveWithItsVersionToolsAndMode(t *testing.T) {
	r := newRig(t)

	view, _ := r.goLive(t, "erlich")

	init := r.history(t, view.ID)[2].(domain.RunInitValidated)
	require.Equal(t, "2.1.332", init.CLIVersion)
	require.Equal(t, []string{"Read"}, init.Tools)
	require.Equal(t, "default", init.PermissionMode)
}

func TestPump_AssistantTextIsRecordedAndDeltasAreLiveOnly(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	live, err := r.svc.SubscribeLive(t.Context(), view.ID)
	require.NoError(t, err)

	session.emit(run.Delta{Text: "he"}, run.Message{Role: "assistant", Text: "hello there"})

	delta := <-live
	require.Equal(t, "he", delta.Text)
	var said []string
	eventually.Until(t, func() bool {
		said = nil
		for _, e := range r.history(t, view.ID) {
			if m, ok := e.(domain.RunMessage); ok {
				said = append(said, string(m.Role)+": "+m.Text)
			}
		}
		return len(said) == 2
	}, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"owner: hello", "assistant: hello there"}, said)
	for _, e := range r.history(t, view.ID) {
		if m, ok := e.(domain.RunMessage); ok && m.Role == domain.RoleAssistant {
			require.True(t, delta.At.Before(m.At), "a preview piece is older than the message that replaces it")
		}
	}
	require.NotContains(t, r.names(t, view.ID), "run.delta")
}

func TestPump_ATurnEndsWithTheUsageItUsed(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	session.emit(
		run.Usage{Model: "haiku", Input: 10, Output: 20, CostUSD: 0.01},
		run.Usage{Model: "sonnet", Input: 1, Output: 2, CacheRead: 3, CacheWrite: 4, CostUSD: 0.02},
		run.TurnCompleted{TerminalReason: "completed"},
	)

	got := r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns == 1 })
	require.False(t, got.TurnRunning)
	completed := r.history(t, view.ID)[len(r.history(t, view.ID))-1].(domain.RunTurnCompleted)
	require.Equal(t, domain.TokenUsage{Input: 11, Output: 22, CacheRead: 3, CacheWrite: 4, CostUSD: 0.03}, completed.Usage)
	require.Equal(t, "completed", completed.TerminalReason)
}

func TestPump_ToolResultsAndUnrecognisedLinesAreRecorded(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	session.emit(run.ToolCompleted{ToolUseID: "toolu_1", IsError: true, Size: 99}, run.Unknown{Raw: []byte(`{"type":"mystery"}`)})

	r.waitForEvent(t, view.ID, "runtime.unknown_event")
	require.Contains(t, r.names(t, view.ID), "tool.completed")
}

func TestSend_ARunningSessionGetsTheMessageAndTheLogRecordsIt(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	require.NoError(t, r.svc.Send(t.Context(), view.ID, " and the tests "))

	require.Equal(t, []string{"hello", "and the tests"}, session.sentTexts())
	require.Equal(t, 2, countNamed(r.names(t, view.ID), "run.message"))
}

func countNamed(names []string, name string) int {
	n := 0
	for _, x := range names {
		if x == name {
			n++
		}
	}
	return n
}

func TestSend_Refusals(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	require.ErrorIs(t, r.svc.Send(t.Context(), "nope", "x"), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Send(t.Context(), view.ID, "   "), domain.ErrInvalid)
	require.ErrorIs(t, r.svc.Send(t.Context(), "00000000-0000-4000-8000-0000000000ff", "x"), domain.ErrNotFound)
	session.sendErr = errors.New("stdin closed")
	require.ErrorContains(t, r.svc.Send(t.Context(), view.ID, "x"), "stdin closed")
	require.Equal(t, 1, countNamed(r.names(t, view.ID), "run.message"))
}

func TestStop_EndsTheSessionAndRecordsHowItEnded(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.exit = run.ExitInfo{Code: 0, Swept: 3}

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))

	require.Equal(t, []time.Duration{2 * time.Second}, session.stopCalls())
	got := r.view(t, view.ID)
	require.Equal(t, "ended", got.State)
	require.Equal(t, "stopped", got.EndedAs)
	ended := r.history(t, view.ID)[len(r.history(t, view.ID))-1].(domain.RunEnded)
	require.Equal(t, 3, ended.Swept)
	require.ErrorIs(t, r.svc.Send(t.Context(), view.ID, "x"), domain.ErrConflict)
	_, err := r.svc.SubscribeLive(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	r.start(t, "erlich", "a new run")
}

func TestStop_AStoppedRunStopsOnlyOnce(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() { _ = r.svc.Stop(t.Context(), view.ID) })
	}
	wg.Wait()

	require.Len(t, session.stopCalls(), 1)
	require.Equal(t, 1, countNamed(r.names(t, view.ID), "run.ended"))
}

func TestPump_TheProcessDyingMidRunInterruptsTheRunAndFreesThePersona(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	session.crash(137)

	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	require.Contains(t, r.names(t, view.ID), "run.interrupted")
	r.start(t, "erlich", "again")
}

func TestStop_AnInterruptedRunIsEndedFromTheStore(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.crash(1)
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })

	require.NoError(t, r.svc.Stop(t.Context(), view.ID))

	require.Equal(t, "ended", r.view(t, view.ID).State)
}

func TestPump_TheProcessDyingBeforeInitIsAFailedStart(t *testing.T) {
	r := newRig(t)
	view, session := r.start(t, "erlich", "hello")

	session.crash(2)

	got := r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "ended" })
	require.Equal(t, "start_failed", got.EndedAs)
}

func TestStart_AFailedRuntimeEndsTheRunAndFreesThePersona(t *testing.T) {
	r := newRig(t)
	r.rt.startErr = run.ErrUnsafeRuntime

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	require.ErrorIs(t, err, run.ErrUnsafeRuntime)
	history, err := r.svc.History(t.Context(), "", 0, 10)
	require.NoError(t, err)
	require.Len(t, history.Runs, 1)
	require.Equal(t, "ended", history.Runs[0].State)
	require.Equal(t, "start_failed", history.Runs[0].EndedAs)
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Empty(t, desk.Runs, "an ended run is not on the desk")
	r.rt.startErr = nil
	r.start(t, "erlich", "second try")
}

func TestStart_Refusals(t *testing.T) {
	r := newRig(t)
	r.start(t, "erlich", "hello")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "again"})
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "nobody", Prompt: "hi"})
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "Not Valid", Prompt: "hi"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "  "})
	require.ErrorIs(t, err, domain.ErrInvalid)

	r.ws.failure = run.ErrWorkspaceUnavailable
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.ErrorIs(t, err, run.ErrWorkspaceUnavailable)
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, desk.Runs, 1)
}

func TestStart_AFirstPromptThatCannotBeSentEndsTheRunAndReportsIt(t *testing.T) {
	r := newRig(t)
	r.rt.sessions = nil
	original := r.rt
	r.rt = &fakeRuntime{}
	r.svc = run.New(r.store, brokenSend{original}, r.ws, newManualEnv())

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	require.ErrorContains(t, err, "stdin closed")
	r.svc.Wait()
}

type brokenSend struct{ *fakeRuntime }

func (b brokenSend) Start(ctx context.Context, spec run.SessionSpec) (run.Session, error) {
	s, err := b.fakeRuntime.Start(ctx, spec)
	if err == nil {
		s.(*fakeSession).sendErr = errors.New("stdin closed")
	}
	return s, err
}

func TestPump_AFailedLoginStopsTheSessionAndEndsTheRun(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	session.emit(run.Status{Kind: run.StatusAuthFailed, Detail: "Not logged in"})

	got := r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "ended" })
	require.Equal(t, "auth_failed", got.EndedAs)
	require.Len(t, session.stopCalls(), 1)
}

func TestController_JudgesEveryToolCallByTheDomainPolicyAndRecordsIt(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{NoBreakers: true} }})
	view, session := r.goLive(t, "erlich")
	ctl := session.spec.Controller
	tests := []struct {
		tool, input string
		verdict     run.Verdict
	}{
		{"Bash", `{"command":"go test ./..."}`, run.VerdictLeftToRuntime},
		{"Bash", `{"command":"cat ~/.ssh/id_rsa"}`, run.VerdictLeftToRuntime},
		{"Read", `{"file_path":"/data/engine/scv.db"}`, run.VerdictLeftToRuntime},
		{"Write", `{"file_path":"/home/me/.zshrc","content":"x"}`, run.VerdictLeftToRuntime},
		{"Write", `{"file_path":"/data/engine/scv.db","content":"x"}`, run.VerdictDeny},
		{"Write", `{"file_path":"~/../../data/run/ui-token","content":"x"}`, run.VerdictDeny},
		{"Write", `{"file_path":3}`, run.VerdictDeny},
		{"Write", `{"file_path":"\ufeff~/x","content":"x"}`, run.VerdictDeny},
		{"AskUserQuestion", `{"questions":[{"question":"Which?"}]}`, run.VerdictDeny},
		{"WebFetch", `{"url":"https://example.com"}`, run.VerdictLeftToRuntime},
	}
	for i, tt := range tests {
		got, err := ctl.Decide(t.Context(), run.ToolRequest{SessionID: view.ID, ToolUseID: "toolu_" + string(rune('a'+i)), Tool: tt.tool, Input: []byte(tt.input)})

		require.NoError(t, err)
		require.Equal(t, tt.verdict, got.Verdict, tt.tool+" "+tt.input)
		require.NotEmpty(t, got.Reason)
	}

	eventually.Until(t, func() bool { return countNamed(r.names(t, view.ID), "tool.requested") == len(tests) }, 5*time.Second, 5*time.Millisecond)
	first := r.history(t, view.ID)
	var verdicts []domain.Verdict
	for _, e := range first {
		if tr, ok := e.(domain.ToolRequested); ok {
			verdicts = append(verdicts, tr.Verdict)
		}
	}
	require.Contains(t, verdicts, domain.VerdictDeny)
}

func TestSnapshot_ListsRunsInTheOrderTheyStartedAsOfTheLog(t *testing.T) {
	r := newRig(t)
	first, _ := r.start(t, "erlich", "one")
	second, _ := r.start(t, "jared", "two")

	desk, err := r.svc.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{first.ID, second.ID}, []string{desk.Runs[0].ID, desk.Runs[1].ID})
	require.EqualValues(t, 4, desk.AsOf)
}

func TestActor_ManyWritersAtOnceNeverLoseOrReorderTheLog(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { require.NoError(t, r.svc.Send(t.Context(), view.ID, "more")) })
	}
	for range 50 {
		session.emit(run.Message{Role: "assistant", Text: "tick"})
	}
	wg.Wait()

	eventually.Until(t, func() bool { return countNamed(r.names(t, view.ID), "run.message") == 1+10+50 }, 5*time.Second, 5*time.Millisecond)
	entries, err := r.store.RunHistory(t.Context(), domain.RunID(view.ID), 0, 1000)
	require.NoError(t, err)
	for i := 1; i < len(entries); i++ {
		require.Greater(t, entries[i].Seq, entries[i-1].Seq)
	}
}
