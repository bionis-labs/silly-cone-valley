package run_test

import (
	"context"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestInterrupt_ACancelledTurnIsRecordedAndTheRunStaysLive(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	got, err := r.svc.Interrupt(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, run.InterruptView{Cancelled: true}, got)
	require.Equal(t, 1, session.cuts)
	interrupted := eventsOf[domain.RunTurnInterrupted](r.history(t, view.ID))
	require.Len(t, interrupted, 1)
	require.False(t, interrupted[0].Escalated)
	require.Equal(t, "live", r.view(t, view.ID).State)
}

func TestInterrupt_WhenThereWasNothingToCancelNothingIsRecorded(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.cut = run.InterruptResult{}

	got, err := r.svc.Interrupt(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, run.InterruptView{}, got)
	require.Zero(t, countNamed(r.names(t, view.ID), "run.turn.interrupted"))
}

func TestInterrupt_AnEscalationKillsTheSessionAndTheRunIsInterruptedAsEscalated(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.cut = run.InterruptResult{Escalated: true}

	got, err := r.svc.Interrupt(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, got.Escalated)
	session.crash(137)

	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	reasons := eventsOf[domain.RunInterrupted](r.history(t, view.ID))
	require.Len(t, reasons, 1)
	require.Equal(t, domain.InterruptEscalated, reasons[0].Reason)
	require.True(t, eventsOf[domain.RunTurnInterrupted](r.history(t, view.ID))[0].Escalated)
}

func TestInterrupt_Refusals(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")

	_, err := r.svc.Interrupt(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Interrupt(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
	session.cutErr = context.DeadlineExceeded
	_, err = r.svc.Interrupt(t.Context(), view.ID)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NoError(t, r.svc.Stop(t.Context(), view.ID))
	_, err = r.svc.Interrupt(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestStart_NoMoreThanTheConfiguredTwoRunsAreLiveAtOnce(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{MaxLive: 2} }})
	first, _ := r.start(t, "erlich", "one")
	r.start(t, "jared", "two")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "richard", Prompt: "three"})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "already live")
	require.NoError(t, r.svc.Stop(t.Context(), first.ID))
	r.start(t, "richard", "three")
}

func TestStart_ACapChangedWhileTheEngineRunsCountsAtTheNextStartAndWakesWhoWaits(t *testing.T) {
	var cap atomic.Int64
	cap.Store(1)
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{MaxLive: int(cap.Load())} }})
	observer := &recordingObserver{}
	r.svc.WithObserver(observer)
	first, _ := r.start(t, "erlich", "one")
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "two"})
	require.ErrorIs(t, err, domain.ErrConflict)

	r.svc.SettingsChanged(domain.LiveModelFast)
	r.svc.SettingsChanged(domain.LiveBreakers)
	require.Zero(t, observer.capsChanged(), "a model or the breakers free no place")
	cap.Store(2)
	r.svc.SettingsChanged(domain.LiveMaxLive)

	require.Equal(t, 1, observer.capsChanged(), "the schedulers are told to look again")
	require.Zero(t, observer.lanesOpened(), "the lane did not open: stalled checks and retries are left as they are")
	r.start(t, "jared", "two")
	require.Equal(t, 2, r.svc.Live().Limit)
	cap.Store(1)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "richard", Prompt: "three"})
	require.ErrorIs(t, err, domain.ErrConflict, "a lower cap refuses the next start")
	require.Equal(t, 2, r.svc.Live().Count, "and never stops a run that is live")
	require.NotEqual(t, "ended", r.view(t, first.ID).State)
}

func TestStart_ARunHoldingAnApprovalKeepsItsSlot(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{MaxLive: 2} }})
	view, session := r.goLive(t, "erlich")
	r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	r.openCards(t, view.ID, 1)
	r.start(t, "jared", "two")

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "richard", Prompt: "three"})

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestStart_WithNoConfiguredCapEveryPersonaCanHaveARunLiveAtOnce(t *testing.T) {
	r := newRig(t)
	personas := []string{"erlich", "jared", "richard", "dinesh", "carla", "gilfoyle", "bighead"}
	for _, persona := range personas {
		r.start(t, persona, "go")
	}

	live := r.svc.Live()
	require.Zero(t, live.Limit, "no cap")
	require.Equal(t, len(personas), live.Count)
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Zero(t, desk.MaxLive)
}

func TestStart_StartsAreSpacedByTheConfiguredGap(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: 5 * time.Second})
	r.env.freeze()
	r.start(t, "erlich", "one")
	done := make(chan error, 1)
	go func() {
		_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "two"})
		done <- err
	}()

	eventually.Until(t, func() bool { return r.env.timerCount() == 1 }, 5*time.Second, 5*time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("the second start did not wait for the gap: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	require.Positive(t, r.env.waits[0])
	require.LessOrEqual(t, r.env.waits[0], 5*time.Second)
	r.env.fire(0)

	require.NoError(t, <-done)
	require.Len(t, r.rt.sessions, 2)
}

func TestStart_AStartStillWaitingForItsTurnIsRefusedWhenTheEngineDrains(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: 5 * time.Second})
	r.env.freeze()
	r.start(t, "erlich", "one")
	done := make(chan error, 1)
	go func() {
		_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "two"})
		done <- err
	}()
	eventually.Until(t, func() bool { return r.env.timerCount() == 1 }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, r.svc.Drain(t.Context()))

	select {
	case err := <-done:
		require.ErrorIs(t, err, run.ErrShuttingDown)
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting start kept waiting after Drain")
	}
	require.Len(t, r.rt.sessions, 1)
}

func TestStart_AStartThatIsGivenUpWhileWaitingFreesItsSlotAndLeavesNoRun(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: 5 * time.Second})
	r.env.freeze()
	r.start(t, "erlich", "one")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := r.startOwned(ctx, run.StartInput{PersonaID: "jared", Prompt: "two"})
		done <- err
	}()
	eventually.Until(t, func() bool { return r.env.timerCount() == 1 }, 5*time.Second, 5*time.Millisecond)

	cancel()

	require.ErrorIs(t, <-done, context.Canceled)
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, desk.Runs, 1)
}

func TestLane_AFailedLoginPausesNewStartsUntilTheOwnerConfirmsANewLogin(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	session.emit(run.Status{Kind: run.StatusAuthFailed})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "ended" })

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "lane is paused")
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.True(t, desk.LanePaused)

	r.svc.ConfirmLogin()

	r.start(t, "jared", "hi")
	desk, err = r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.False(t, desk.LanePaused)
}

func reopen(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, s.Close()) })
	return s
}

func seededRun(t *testing.T, id, persona string, moves ...func(domain.Run) (domain.Run, []domain.Event, error)) domain.Run {
	t.Helper()
	runID, err := domain.ParseRunID(id)
	require.NoError(t, err)
	workspace, err := domain.ParseWorkspace("/data/ws/" + id)
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	r, _ := domain.StartRunInSession(runID, domain.PersonaID(persona), workspace, model, 0, true, "", false, time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC))
	for _, move := range moves {
		var err error
		r, _, err = move(r)
		require.NoError(t, err)
	}
	return r
}

func goLiveMove(r domain.Run) (domain.Run, []domain.Event, error) {
	return r.InitValidated(domain.RuntimeInit{CLIVersion: "2.1.332"}, time.Date(2026, 11, 25, 9, 1, 0, 0, time.UTC))
}

func askMove(r domain.Run) (domain.Run, []domain.Event, error) {
	return r.OpenApproval(domain.ApprovalRequest{ID: "11111111-1111-4111-8111-111111111111", ToolUseID: "toolu_1", Tool: "Bash", Input: []byte(`{"command":"rm -rf x"}`), Tier: domain.TierT2, Cause: domain.CauseRuntimeAsk}, time.Date(2026, 11, 25, 9, 2, 0, 0, time.UTC))
}

func TestRecover_ARestartInterruptsEveryRunThatWasMovingAndSweepsItsFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "engine.db")
	first := reopen(t, path)
	waiting := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, askMove)
	starting := seededRun(t, "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "jared")
	hibernated := seededRun(t, "cccccccc-cccc-4ccc-8ccc-cccccccccccc", "richard", goLiveMove, func(r domain.Run) (domain.Run, []domain.Event, error) { return r.Drain(time.Now()) })
	ended := seededRun(t, "dddddddd-dddd-4ddd-8ddd-dddddddddddd", "dinesh", goLiveMove, func(r domain.Run) (domain.Run, []domain.Event, error) {
		return r.Stop(domain.ProcessExit{}, time.Now())
	})
	resuming := seededRun(t, "ffffffff-ffff-4fff-8fff-ffffffffffff", "monica", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptProcessExit, time.Now())
	}, func(d domain.Run) (domain.Run, []domain.Event, error) { return d.Resume() })
	interrupted := seededInterrupted(t, "99999999-9999-4999-8999-999999999999", "gilfoyle")
	for _, r := range []domain.Run{waiting, starting, hibernated, ended, resuming, interrupted} {
		require.NoError(t, first.SaveRun(t.Context(), r))
	}
	require.NoError(t, first.Close())

	store := reopen(t, path)
	rt := &fakeRuntime{}
	svc := run.New(store, rt, &fakeWorkspaces{}, newManualEnv())

	require.NoError(t, svc.Recover(t.Context()))

	snap, err := store.Runs(t.Context())
	require.NoError(t, err)
	states := map[string]domain.RunState{}
	for _, r := range snap.Runs {
		states[r.ID().String()] = r.State()
	}
	require.Equal(t, domain.RunStateInterrupted, states[waiting.ID().String()])
	require.Equal(t, domain.RunStateInterrupted, states[starting.ID().String()])
	require.Equal(t, domain.RunStateHibernated, states[hibernated.ID().String()])
	require.Equal(t, domain.RunStateEnded, states[ended.ID().String()])
	require.Equal(t, domain.RunStateInterrupted, states[resuming.ID().String()])
	require.Equal(t, domain.RunStateInterrupted, states[interrupted.ID().String()])
	got, err := store.GetRun(t.Context(), waiting.ID())
	require.NoError(t, err)
	require.Empty(t, got.OpenApprovals())
	require.Equal(t, domain.CloseEngineRestart, got.Approvals()[0].Reason())
	require.ElementsMatch(t, []string{waiting.Workspace().String(), starting.Workspace().String(), resuming.Workspace().String()}, rt.swept)
	history, err := store.RunHistory(t.Context(), waiting.ID(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, domain.InterruptEngineRestart, history[len(history)-1].Event.(domain.RunInterrupted).Reason)
}

func TestRecover_RunsTwiceChangesNothingTheSecondTime(t *testing.T) {
	r := newRig(t)
	live := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove)
	require.NoError(t, r.store.SaveRun(t.Context(), live))
	require.NoError(t, r.svc.Recover(t.Context()))
	before, err := r.store.Runs(t.Context())
	require.NoError(t, err)

	require.NoError(t, r.svc.Recover(t.Context()))

	after, err := r.store.Runs(t.Context())
	require.NoError(t, err)
	require.Equal(t, before.AsOf, after.AsOf)
}

func TestResume_AnInterruptedRunContinuesInItsFolderAfterTheRestartTurn(t *testing.T) {
	r := newRig(t)
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptEngineRestart, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	id := interrupted.ID().String()

	view, err := r.svc.Resume(t.Context(), id)

	require.NoError(t, err)
	require.Equal(t, "resuming", view.State)
	session := r.rt.last()
	require.True(t, session.spec.Resume)
	require.Equal(t, id, session.spec.ID)
	require.Equal(t, id, session.spec.Session, "a run recorded before persona sessions resumes under its own id")
	require.Equal(t, interrupted.Workspace().String(), session.spec.Dir)
	require.Len(t, session.sentTexts(), 1)
	require.Contains(t, session.sentTexts()[0], "The engine restarted")
	session.emit(run.SessionStarted{SessionID: id, Tools: []string{"Read"}, PermissionMode: "default"})
	r.waitFor(t, id, func(v run.RunView) bool { return v.State == "live" })
	require.Len(t, eventsOf[domain.RunResumed](r.history(t, id)), 1)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "again"})
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestResume_Refusals(t *testing.T) {
	r := newRig(t)
	view, _ := r.goLive(t, "erlich")
	ended := seededRun(t, "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "jared", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Stop(domain.ProcessExit{}, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), ended))

	_, err := r.svc.Resume(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Resume(t.Context(), "00000000-0000-4000-8000-0000000000ff")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Resume(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Resume(t.Context(), ended.ID().String())
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestResume_ARuntimeThatWillNotStartLeavesTheRunInterruptedAndFreesThePersona(t *testing.T) {
	r := newRig(t)
	interrupted := seededRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich", goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptProcessExit, time.Now())
	})
	require.NoError(t, r.store.SaveRun(t.Context(), interrupted))
	r.rt.startErr = run.ErrStartFailed

	_, err := r.svc.Resume(t.Context(), interrupted.ID().String())

	require.ErrorIs(t, err, run.ErrStartFailed)
	require.Equal(t, "interrupted", r.view(t, interrupted.ID().String()).State)
	reasons := eventsOf[domain.RunInterrupted](r.history(t, interrupted.ID().String()))
	require.Equal(t, domain.InterruptResumeFailed, reasons[len(reasons)-1].Reason)
	r.rt.startErr = nil
	r.start(t, "erlich", "fresh run")
}

func TestDrain_StopsEverySessionHibernatesItsRunAndClosesTheCardsFirst(t *testing.T) {
	r := newRig(t)
	waiting, waitingSession := r.goLive(t, "erlich")
	other, otherSession := r.goLive(t, "jared")
	answer := r.ask(t.Context(), waitingSession, "toolu_1", "Bash", bashInput("rm -rf ../build"))
	r.openCards(t, waiting.ID, 1)

	require.NoError(t, r.svc.Drain(t.Context()))

	require.False(t, settled(t, answer).Allow)
	for _, id := range []string{waiting.ID, other.ID} {
		require.Equal(t, "hibernated", r.view(t, id).State)
	}
	require.Equal(t, []time.Duration{2 * time.Second}, waitingSession.stopCalls())
	require.Equal(t, []time.Duration{2 * time.Second}, otherSession.stopCalls())
	expired := eventsOf[domain.ApprovalExpired](r.history(t, waiting.ID))
	require.Equal(t, domain.CloseDrained, expired[0].Reason)
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "richard", Prompt: "late"})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "shutting down")
}

func TestDrain_ARunThatWasStillStartingIsMarkedInterrupted(t *testing.T) {
	r := newRig(t)
	view, _ := r.start(t, "erlich", "hello")

	require.NoError(t, r.svc.Drain(t.Context()))

	require.Equal(t, "interrupted", r.view(t, view.ID).State)
}

func (r *rig) waitForStartCalls(t *testing.T, n int) {
	t.Helper()
	eventually.Until(t, func() bool {
		r.rt.mu.Lock()
		defer r.rt.mu.Unlock()
		return len(r.rt.calls) >= n
	}, 5*time.Second, time.Millisecond)
}

func waitReturns(t *testing.T, svc *run.Service) {
	t.Helper()
	returned := make(chan struct{})
	go func() { svc.Wait(); close(returned) }()
	eventually.Until(t, func() bool {
		select {
		case <-returned:
			return true
		default:
			return false
		}
	}, 5*time.Second, time.Millisecond)
}

func TestDrain_ARunStillStartingWhenDrainBeginsIsStoppedOnceItsSessionIsUp(t *testing.T) {
	r := newRig(t)
	r.rt.startGate = make(chan struct{})
	started := make(chan error, 1)
	go func() {
		_, err := r.startOwned(context.Background(), run.StartInput{PersonaID: "richard", Prompt: "hi"})
		started <- err
	}()
	r.waitForStartCalls(t, 1)

	require.NoError(t, r.svc.Drain(t.Context()))
	close(r.rt.startGate)
	<-started

	s := r.rt.last()
	eventually.Until(t, func() bool { return len(s.stopCalls()) == 1 }, 5*time.Second, time.Millisecond)
	waitReturns(t, r.svc)
}

func TestDrainThenWait_WaitsForARunThatIsStillStartingAndStopsIt(t *testing.T) {
	for range 200 {
		r := newRig(t)
		r.rt.startGate = make(chan struct{})
		var waitReturned, returnedBeforeStartEnded atomic.Bool
		r.rt.afterStart = func() { returnedBeforeStartEnded.Store(waitReturned.Load()) }
		started := make(chan error, 1)
		go func() {
			_, err := r.startOwned(context.Background(), run.StartInput{PersonaID: "richard", Prompt: "hi"})
			started <- err
		}()
		r.waitForStartCalls(t, 1)
		require.NoError(t, r.svc.Drain(t.Context()))
		waited := make(chan struct{})
		go func() {
			r.svc.Wait()
			waitReturned.Store(true)
			close(waited)
		}()
		for range 20 {
			runtime.Gosched()
		}

		close(r.rt.startGate)
		<-started
		<-waited

		require.False(t, returnedBeforeStartEnded.Load(), "Wait returned while a start was still in progress")
		require.Len(t, r.rt.last().stopCalls(), 1)
	}
}

func TestDrain_AResumeStillStartingWhenDrainBeginsIsStoppedOnceItsSessionIsUp(t *testing.T) {
	r := newRig(t)
	view, _ := r.goLive(t, "erlich")
	require.NoError(t, r.svc.Drain(t.Context()))
	next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond, StopGrace: 2 * time.Second}).WithTaskRuns(chatClaim(view.ID))
	r.rt.startGate = make(chan struct{})
	r.rt.mu.Lock()
	before := len(r.rt.calls)
	r.rt.mu.Unlock()
	resumed := make(chan error, 1)
	go func() {
		_, err := next.Resume(context.Background(), view.ID)
		resumed <- err
	}()
	r.waitForStartCalls(t, before+2)

	require.NoError(t, next.Drain(t.Context()))
	close(r.rt.startGate)
	<-resumed

	s := r.rt.last()
	eventually.Until(t, func() bool { return len(s.stopCalls()) == 1 }, 5*time.Second, time.Millisecond)
	waitReturns(t, next)
}

func TestDrain_StopsWaitingWhenTheCallersDeadlinePasses(t *testing.T) {
	r := newRig(t)
	_, session := r.goLive(t, "erlich")
	session.mu.Lock()
	session.stopGate = make(chan struct{})
	session.mu.Unlock()
	t.Cleanup(func() { close(session.stopGate) })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := r.svc.Drain(ctx)

	require.ErrorIs(t, err, context.Canceled)
}

func TestDrain_AHibernatedRunResumesUnderANewService(t *testing.T) {
	r := newRig(t)
	view, _ := r.goLive(t, "erlich")
	require.NoError(t, r.svc.Drain(t.Context()))

	next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond}).WithTaskRuns(chatClaim(view.ID))
	resumed, err := next.Resume(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "resuming", resumed.State)
	t.Cleanup(func() { r.rt.last().crash(0); next.Wait() })
}

func TestDetail_ReturnsTheRunAndItsOwnEventsInPages(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	r.start(t, "jared", "someone else")
	session.emit(run.Message{Role: "assistant", Text: "one"})
	session.emit(run.Message{Role: "assistant", Text: "two"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return len(r.history(t, view.ID)) >= 5 })

	first, err := r.svc.Detail(t.Context(), view.ID, 0, 2)
	require.NoError(t, err)
	require.Equal(t, view.ID, first.Run.ID)
	require.Len(t, first.Events, 2)
	require.True(t, first.More)
	for _, e := range first.Events {
		owner, ok := domain.RunOf(e.Event)
		require.True(t, ok)
		require.Equal(t, view.ID, owner.String())
	}

	rest, err := r.svc.Detail(t.Context(), view.ID, first.Events[1].Seq, 100)
	require.NoError(t, err)
	require.False(t, rest.More)
	require.Greater(t, rest.Events[0].Seq, first.Events[1].Seq)
}

func TestDetail_Refusals(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Detail(t.Context(), "nope", 0, 0)
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = r.svc.Detail(t.Context(), "00000000-0000-4000-8000-0000000000ff", 0, 0)
	require.ErrorIs(t, err, run.ErrUnknownRun)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestErrors_AreTheirOwnKindAndStillTheirDomainKind(t *testing.T) {
	r := newRig(t)
	r.start(t, "erlich", "one")
	_, busy := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "again"})
	require.ErrorIs(t, busy, run.ErrRunBusy)
	require.ErrorIs(t, busy, domain.ErrConflict)
	require.NotErrorIs(t, busy, run.ErrLanePaused)
}

func seededInterrupted(t *testing.T, id, persona string) domain.Run {
	t.Helper()
	return seededRun(t, id, persona, goLiveMove, func(d domain.Run) (domain.Run, []domain.Event, error) {
		return d.Interrupted(domain.InterruptProcessExit, time.Now())
	})
}

func TestResume_ACliThatDiesBeforeItsFirstInitLeavesTheRunResumableAgain(t *testing.T) {
	r := newRig(t)
	stored := seededInterrupted(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	id := stored.ID().String()
	_, err := r.svc.Resume(t.Context(), id)
	require.NoError(t, err)

	r.rt.last().crash(1)

	r.waitFor(t, id, func(v run.RunView) bool { return v.State == "interrupted" })
	reasons := eventsOf[domain.RunInterrupted](r.history(t, id))
	require.Equal(t, domain.InterruptResumeFailed, reasons[len(reasons)-1].Reason)
	_, err = r.svc.Resume(t.Context(), id)
	require.NoError(t, err)
}

func TestResume_ARestartTurnThatCannotBeSentLeavesTheRunInterruptedNotStopped(t *testing.T) {
	r := newRig(t)
	stored := seededInterrupted(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	id := stored.ID().String()
	r.rt.sendErr = run.ErrSessionClosed

	_, err := r.svc.Resume(t.Context(), id)

	require.ErrorIs(t, err, run.ErrSessionClosed)
	r.waitFor(t, id, func(v run.RunView) bool { return v.State == "interrupted" })
	reasons := eventsOf[domain.RunInterrupted](r.history(t, id))
	require.Equal(t, domain.InterruptResumeFailed, reasons[len(reasons)-1].Reason)
	r.rt.sendErr = nil
	_, err = r.svc.Resume(t.Context(), id)
	require.NoError(t, err)
}

func TestStart_AClientThatHangsUpWhileTheCliStartsDoesNotEndTheRun(t *testing.T) {
	r := newRig(t)
	ctx, hangUp := context.WithCancel(t.Context())
	r.rt.afterStart = hangUp

	view, err := r.startOwned(ctx, run.StartInput{PersonaID: "erlich", Prompt: "hello"})

	require.NoError(t, err)
	require.NotEqual(t, "ended", r.view(t, view.ID).State)
	require.Equal(t, []string{"hello"}, r.rt.last().sentTexts())
}

func TestResume_AClientThatHangsUpWhileTheCliStartsDoesNotEndTheRun(t *testing.T) {
	r := newRig(t)
	stored := seededInterrupted(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	ctx, hangUp := context.WithCancel(t.Context())
	r.rt.afterStart = hangUp

	_, err := r.svc.Resume(ctx, stored.ID().String())

	require.NoError(t, err)
	require.Equal(t, "resuming", r.view(t, stored.ID().String()).State)
	require.Len(t, r.rt.last().sentTexts(), 1)
}

func TestStop_WhileTheCliIsStillStartingIsRefusedAndTheRunGoesLiveAfterwards(t *testing.T) {
	r := newRig(t)
	gate := make(chan struct{})
	r.rt.startGate = gate
	started := make(chan error, 1)
	go func() {
		_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "erlich", Prompt: "hello"})
		started <- err
	}()
	var id string
	eventually.Until(t, func() bool {
		desk, err := r.svc.Snapshot(t.Context())
		if err != nil || len(desk.Runs) == 0 {
			return false
		}
		id = desk.Runs[0].ID
		return true
	}, 5*time.Second, 5*time.Millisecond)

	err := r.svc.Stop(t.Context(), id)
	close(gate)

	require.ErrorIs(t, err, run.ErrRunBusy)
	require.NoError(t, <-started)
	require.NotEqual(t, "ended", r.view(t, id).State)
	require.NoError(t, r.svc.Stop(t.Context(), id))
}

func TestResume_WhileAnotherResumeIsStillStartingIsRefused(t *testing.T) {
	r := newRig(t)
	stored := seededInterrupted(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	require.NoError(t, r.store.SaveRun(t.Context(), stored))
	id := stored.ID().String()
	gate := make(chan struct{})
	r.rt.startGate = gate
	first := make(chan error, 1)
	go func() {
		_, err := r.svc.Resume(t.Context(), id)
		first <- err
	}()
	eventually.Until(t, func() bool { return r.view(t, id).State == "resuming" }, 5*time.Second, 5*time.Millisecond)

	_, second := r.svc.Resume(t.Context(), id)
	stop := r.svc.Stop(t.Context(), id)
	close(gate)

	require.ErrorIs(t, second, run.ErrRunBusy)
	require.ErrorIs(t, stop, run.ErrRunBusy)
	require.NoError(t, <-first)
	require.Equal(t, "resuming", r.view(t, id).State)
}

func TestResume_SweepsTheFolderBeforeTheCliStarts(t *testing.T) {
	r := newRig(t)
	stored := seededInterrupted(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	require.NoError(t, r.store.SaveRun(t.Context(), stored))

	_, err := r.svc.Resume(t.Context(), stored.ID().String())

	require.NoError(t, err)
	require.Equal(t, []string{stored.Workspace().String()}, r.rt.swept)
	require.Equal(t, []string{"sweep", "start"}, r.rt.calls)
}

func TestInterrupt_ASecondInterruptWhileOneIsRunningIsRefused(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	gate := make(chan struct{})
	session.cutGate = gate
	first := make(chan error, 1)
	go func() {
		_, err := r.svc.Interrupt(t.Context(), view.ID)
		first <- err
	}()
	eventually.Until(t, func() bool {
		session.mu.Lock()
		defer session.mu.Unlock()
		return session.cuts == 1
	}, 5*time.Second, 5*time.Millisecond)

	refused := make(chan error, 1)
	go func() {
		_, err := r.svc.Interrupt(t.Context(), view.ID)
		refused <- err
	}()
	select {
	case second := <-refused:
		require.ErrorIs(t, second, domain.ErrConflict)
	case <-time.After(2 * time.Second):
		close(gate)
		t.Fatal("the second interrupt was not refused")
	}
	close(gate)
	require.NoError(t, <-first)
	require.Equal(t, 1, session.cuts)
	require.Len(t, eventsOf[domain.RunTurnInterrupted](r.history(t, view.ID)), 1)
}

func TestStopped_ListsRunsThatAreHibernatedOrInterruptedAndNoOthers(t *testing.T) {
	r := newRig(t)
	hibernated, _ := r.goLive(t, "jared")
	crashed, crashedSession := r.goLive(t, "richard")
	ended, _ := r.goLive(t, "dinesh")
	require.NoError(t, r.svc.Stop(t.Context(), ended.ID))
	r.waitFor(t, ended.ID, func(v run.RunView) bool { return v.State == "ended" })
	crashedSession.crash(3)
	r.waitFor(t, crashed.ID, func(v run.RunView) bool { return v.State == "interrupted" })
	live, _ := r.goLive(t, "erlich")
	got, err := r.svc.Stopped(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.RunID{domain.RunID(crashed.ID)}, got)
	require.NoError(t, r.svc.Drain(t.Context()))

	got, err = r.svc.Stopped(t.Context())

	require.NoError(t, err)
	require.ElementsMatch(t, []domain.RunID{domain.RunID(hibernated.ID), domain.RunID(crashed.ID), domain.RunID(live.ID)}, got)
}
