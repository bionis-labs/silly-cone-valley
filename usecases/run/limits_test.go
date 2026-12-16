package run_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	carryOn        = "Your usage limit has reset. Carry on from where you stopped."
	carryOnByOwner = "The owner started new runs again. Carry on from where you stopped; if the limit is still reached, say so and stop."
)

func limitedRig(t *testing.T) (*rig, run.RunView, *fakeSession) {
	t.Helper()
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, ResumeJitter: func() time.Duration { return 7 * time.Second }})
	view, session := r.goLive(t, "erlich")
	r.env.freeze()
	return r, view, session
}

func (r *rig) hitLimit(t *testing.T, view run.RunView, s *fakeSession, resetsIn time.Duration) {
	t.Helper()
	status := run.Status{Kind: run.StatusUsageLimit, Detail: "You've hit your session limit", Window: "five_hour", Utilization: 1}
	if resetsIn > 0 {
		status.ResetsAt = r.env.at().Add(resetsIn)
	}
	s.emit(status, run.TurnCompleted{IsError: true, TerminalReason: "error"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)
}

func (r *rig) reopen(t *testing.T, timer int) {
	t.Helper()
	eventually.Until(t, func() bool { return r.env.timerCount() > timer }, 5*time.Second, 5*time.Millisecond)
	r.env.fire(timer)
}

func TestLimit_AUsageLimitPausesTheLaneUntilTheResetPlusJitterAndRefusesNewRuns(t *testing.T) {
	r, view, session := limitedRig(t)
	resets := r.env.at().Add(time.Hour)

	r.hitLimit(t, view, session, time.Hour)

	lane := r.svc.Lane()
	require.Equal(t, run.LaneView{Paused: true, Reason: run.LaneUsage, ResumesAt: resets.Add(7 * time.Second), Detail: "You've hit your session limit"}, lane)
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.ErrorIs(t, err, run.ErrLanePaused)
	require.ErrorContains(t, err, "usage limit")
	require.ErrorContains(t, err, "start again at "+domain.LocalClock(resets.Add(7*time.Second), r.env.at().Location()))
	desk, err := r.svc.Snapshot(t.Context())
	require.NoError(t, err)
	require.True(t, desk.LanePaused)
	require.Equal(t, lane, desk.Lane)
}

func TestLimit_AtTheResetACutOffRunIsToldToCarryOnAndNewRunsStartAtOnce(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	require.Equal(t, []string{"hello"}, session.sentTexts())

	r.env.advance(time.Hour + 8*time.Second)
	r.reopen(t, timers)

	eventually.Until(t, func() bool { return len(session.sentTexts()) == 2 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"hello", carryOn}, session.sentTexts())
	require.False(t, r.svc.Lane().Paused)
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.NoError(t, err, "a second run starts beside the cut-off one at once: there is no ramp after a reset")
}

func TestLimit_WithoutAResetTimeTheLaneBacksOffAndDoublesOnEveryRepeatUntilATurnSucceeds(t *testing.T) {
	r, view, session := limitedRig(t)
	start := r.env.at()
	r.hitLimit(t, view, session, 0)
	require.Equal(t, start.Add(5*time.Minute+7*time.Second), r.svc.Lane().ResumesAt)

	r.env.advance(6 * time.Minute)
	eventually.Until(t, func() bool { return !r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "again"}, run.TurnCompleted{IsError: true})
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)

	require.Equal(t, r.env.at().Add(10*time.Minute+7*time.Second), r.svc.Lane().ResumesAt)
}

func TestLimit_ALaterResetExtendsThePauseButAnEarlierOneNeverShortensIt(t *testing.T) {
	r, view, session := limitedRig(t)
	r.hitLimit(t, view, session, time.Hour)
	until := r.svc.Lane().ResumesAt

	turns := r.view(t, view.ID).Turns
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "earlier", ResetsAt: r.env.at().Add(30 * time.Minute)}, run.TurnCompleted{IsError: true})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns > turns })
	require.Equal(t, until, r.svc.Lane().ResumesAt)
	require.Equal(t, "You've hit your session limit", r.svc.Lane().Detail)

	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "longer", ResetsAt: r.env.at().Add(3 * time.Hour)}, run.TurnCompleted{IsError: true})
	eventually.Until(t, func() bool { return r.svc.Lane().Detail == "longer" }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, r.env.at().Add(3*time.Hour+7*time.Second), r.svc.Lane().ResumesAt)
}

func TestLimit_AnOwnerHoldKeepsTheLaneClosedPastTheResetUntilTheOwnerResumes(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	r.svc.HoldLane()

	r.env.advance(2 * time.Hour)
	r.reopen(t, timers)
	time.Sleep(50 * time.Millisecond)

	require.Equal(t, run.LaneOwner, r.svc.Lane().Reason)
	require.Equal(t, []string{"hello"}, session.sentTexts(), "a held lane does not send the cut-off run on")
	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.ErrorIs(t, err, run.ErrLanePaused)

	require.NoError(t, r.svc.ResumeLane(t.Context()))

	require.False(t, r.svc.Lane().Paused)
	eventually.Until(t, func() bool { return len(session.sentTexts()) == 2 }, 5*time.Second, 5*time.Millisecond)
}

func TestLimit_AnOwnerResumeEndsAUsagePauseEarlyAndTellsTheRunSoInOtherWords(t *testing.T) {
	r, view, session := limitedRig(t)
	r.hitLimit(t, view, session, time.Hour)

	require.NoError(t, r.svc.ResumeLane(t.Context()))

	require.False(t, r.svc.Lane().Paused)
	eventually.Until(t, func() bool { return len(session.sentTexts()) == 2 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, carryOnByOwner, session.sentTexts()[1], "the run is not told a limit reset when the owner only overrode it")
}

func TestLimit_AnOwnerResumeDoesNotLiftTheLoginPause(t *testing.T) {
	r, view, session := limitedRig(t)
	session.emit(run.Status{Kind: run.StatusAuthFailed, Detail: "login"})
	eventually.Until(t, func() bool { return r.svc.Lane().Reason == run.LaneLogin }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, r.svc.ResumeLane(t.Context()))

	require.Equal(t, run.LaneLogin, r.svc.Lane().Reason)
	_ = view
}

func TestLimit_AStaleTimerAfterAManualResumeDoesNotOpenALaterPause(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	require.NoError(t, r.svc.ResumeLane(t.Context()))
	turns := r.view(t, view.ID).Turns
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "again", ResetsAt: r.env.at().Add(2 * time.Hour)}, run.TurnCompleted{IsError: true})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns > turns })
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)

	r.env.advance(time.Hour + 10*time.Second)
	r.reopen(t, timers)
	time.Sleep(50 * time.Millisecond)

	require.True(t, r.svc.Lane().Paused, "the first pause's timer must not end the second pause")
}

func TestLimit_AResetNeverTellsARunMidTurnToCarryOnAndNeverTellsItTwice(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.TurnRunning })

	r.env.advance(2 * time.Hour)
	r.reopen(t, timers)
	time.Sleep(50 * time.Millisecond)

	require.Equal(t, []string{"hello"}, session.sentTexts(), "a run in a turn is left alone")
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "x", ResetsAt: r.env.at().Add(time.Hour)}, run.TurnCompleted{IsError: true})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)
	require.NoError(t, r.svc.ResumeLane(t.Context()))
	require.NoError(t, r.svc.ResumeLane(t.Context()))
	eventually.Until(t, func() bool { return len(session.sentTexts()) >= 2 }, 5*time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	require.Len(t, session.sentTexts(), 2, "twice resumed, told once")
}

func TestLimit_ALimitTurnThatEndsAfterTheResetIsStillToldToCarryOn(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "You've hit your session limit", Window: "five_hour", Utilization: 1, ResetsAt: r.env.at().Add(time.Hour)})
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)

	r.env.advance(time.Hour + 8*time.Second)
	r.reopen(t, timers)
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, []string{"hello"}, session.sentTexts(), "the cut-off turn is still running, so the run is left alone for now")

	session.emit(run.TurnCompleted{IsError: true, TerminalReason: "error"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })
	eventually.Until(t, func() bool { return len(session.sentTexts()) == 2 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []string{"hello", carryOn}, session.sentTexts())
}

func TestLimit_TwoRunsCutOffTogetherDoNotDoubleTheFirstBackoff(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{MaxLive: 2} }, ResumeJitter: func() time.Duration { return 0 }})
	one, first := r.goLive(t, "erlich")
	two, second := r.goLive(t, "jared")
	r.env.freeze()
	start := r.env.at()

	first.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "a"}, run.TurnCompleted{IsError: true})
	second.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "b"}, run.TurnCompleted{IsError: true})
	r.waitFor(t, one.ID, func(v run.RunView) bool { return !v.TurnRunning })
	r.waitFor(t, two.ID, func(v run.RunView) bool { return !v.TurnRunning })

	require.Equal(t, start.Add(5*time.Minute), r.svc.Lane().ResumesAt)
}

func TestLimit_ARunThatWasNotCutOffIsNotToldToCarryOn(t *testing.T) {
	r, view, session := limitedRig(t)
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	session.emit(run.TurnCompleted{TerminalReason: "completed"})
	require.NoError(t, r.svc.Send(t.Context(), view.ID, "new work"))
	session.emit(run.TurnCompleted{TerminalReason: "completed"})
	before := len(session.sentTexts())

	r.env.advance(2 * time.Hour)
	r.reopen(t, timers)
	time.Sleep(50 * time.Millisecond)

	require.Len(t, session.sentTexts(), before)
}

func TestUsage_WindowsAreRememberedAndTheChipShowsFromEightyPercentOrAnActiveLimit(t *testing.T) {
	r, view, session := limitedRig(t)
	soon := r.env.at().Add(time.Hour)

	session.emit(run.Status{Kind: run.StatusWindow, Window: "seven_day", Utilization: 0.4, ResetsAt: soon})
	eventually.Until(t, func() bool {
		usage, err := r.svc.Usage(t.Context(), time.Time{})
		return err == nil && len(usage.Windows) == 1
	}, 5*time.Second, 5*time.Millisecond)
	calm, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.False(t, calm.Chip)

	session.emit(run.Status{Kind: run.StatusRateLimited, Window: "five_hour", Utilization: 0.85, ResetsAt: soon})
	eventually.Until(t, func() bool {
		usage, err := r.svc.Usage(t.Context(), time.Time{})
		return err == nil && usage.Chip
	}, 5*time.Second, 5*time.Millisecond)
	warned, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.Equal(t, []string{"five_hour", "seven_day"}, []string{warned.Windows[0].Kind, warned.Windows[1].Kind})
	require.Equal(t, 0, warned.Limits)

	r.hitLimit(t, view, session, time.Hour)
	limited, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.Equal(t, 1, limited.Limits)
	require.Equal(t, run.LaneUsage, limited.Lane.Reason)
}

func TestUsage_TokensAreSummedPerPersonaFromTheirTurns(t *testing.T) {
	r, view, session := limitedRig(t)
	session.emit(run.Usage{Model: "haiku", Input: 10, Output: 20, CacheRead: 3, CacheWrite: 4}, run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns == 1 })

	usage, err := r.svc.Usage(t.Context(), time.Time{})

	require.NoError(t, err)
	require.Equal(t, []run.PersonaUsage{{PersonaID: "erlich", Runs: 1, Turns: 1, Input: 10, Output: 20, CacheRead: 3, CacheWrite: 4}}, usage.Personas)
}

func TestUsage_SinceCountsOnlyTheTurnsFromThatMomentAndOnlyTheRunsThatHadOne(t *testing.T) {
	r, view, session := limitedRig(t)
	session.emit(run.Usage{Input: 10, Output: 20}, run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns == 1 })
	r.env.advance(time.Hour)
	cut := r.env.at()
	session.emit(run.Usage{Input: 1, Output: 2}, run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns == 2 })

	everything, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	fromCut, err := r.svc.Usage(t.Context(), cut)
	require.NoError(t, err)
	afterBoth, err := r.svc.Usage(t.Context(), cut.Add(time.Minute))
	require.NoError(t, err)

	require.Equal(t, []run.PersonaUsage{{PersonaID: "erlich", Runs: 1, Turns: 2, Input: 11, Output: 22}}, everything.Personas)
	require.Equal(t, []run.PersonaUsage{{PersonaID: "erlich", Runs: 1, Turns: 1, Input: 1, Output: 2}}, fromCut.Personas)
	require.Empty(t, afterBoth.Personas)
}

type fakeDiagnostics struct {
	mu      sync.Mutex
	kinds   []string
	raws    []string
	failure error
}

func (f *fakeDiagnostics) Record(kind, _, raw string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kinds = append(f.kinds, kind)
	f.raws = append(f.raws, raw)
	return f.failure
}

func (f *fakeDiagnostics) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.raws...)
}

func TestLimit_TheRawLimitEventIsKeptForDiagnosisAndAStatusWithoutOneIsNot(t *testing.T) {
	diag := &fakeDiagnostics{failure: errors.New("disk full")}
	r, view, session := limitedRig(t)
	r.svc.WithDiagnostics(diag)

	session.emit(run.Status{Kind: run.StatusWindow, Window: "five_hour", Utilization: 0.5})
	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "limit", Raw: `{"type":"rate_limit_event"}`, Window: "five_hour", Utilization: 1}, run.TurnCompleted{IsError: true})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return !v.TurnRunning })

	require.Equal(t, []string{`{"type":"rate_limit_event"}`}, diag.seen())
	require.True(t, r.svc.Lane().Paused, "a diagnostics log that fails does not stop the pause")
}

func TestLimit_ASuccessfulTurnForgetsTheBackoffSoTheNextLimitStartsFromTheShortestWait(t *testing.T) {
	r, view, session := limitedRig(t)
	r.hitLimit(t, view, session, 0)
	r.env.advance(6 * time.Minute)
	eventually.Until(t, func() bool { return !r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)
	turns := r.view(t, view.ID).Turns
	session.emit(run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns > turns })

	session.emit(run.Status{Kind: run.StatusUsageLimit, Detail: "later"}, run.TurnCompleted{IsError: true})
	eventually.Until(t, func() bool { return r.svc.Lane().Paused }, 5*time.Second, 5*time.Millisecond)

	require.Equal(t, r.env.at().Add(5*time.Minute+7*time.Second), r.svc.Lane().ResumesAt)
}

func TestLimit_WhenTheOwnerReopensTheLaneByHandANewRunStartsAtOnce(t *testing.T) {
	r, view, session := limitedRig(t)
	r.hitLimit(t, view, session, time.Hour)

	require.NoError(t, r.svc.ResumeLane(t.Context()))

	_, err := r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})
	require.NoError(t, err, "the owner said to start now, so a second run starts at once")
}

func TestLimit_TheObserverIsToldWhenTheLaneOpensSoWaitingTasksCanStart(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond})
	observer := &recordingObserver{}
	r.svc.WithObserver(observer)
	view, session := r.goLive(t, "erlich")
	r.env.freeze()
	timers := r.env.timerCount()
	r.hitLimit(t, view, session, time.Hour)
	r.env.advance(2 * time.Hour)

	r.reopen(t, timers)

	eventually.Until(t, func() bool { return observer.lanesOpened() == 1 }, 5*time.Second, 5*time.Millisecond)
}

func TestUsage_AGoodTurnAfterALimitClearsTheWindowThatSaidRejectedSoTheChipGoes(t *testing.T) {
	r, view, session := limitedRig(t)
	r.hitLimit(t, view, session, time.Hour)
	require.NoError(t, r.svc.ResumeLane(t.Context()))
	require.True(t, r.svc.Chip())
	turns := r.view(t, view.ID).Turns

	session.emit(run.TurnCompleted{TerminalReason: "completed"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.Turns > turns })

	require.False(t, r.svc.Chip(), "the run worked again, so the rejected window no longer holds")
	usage, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.Empty(t, usage.Windows)
}

func TestLimit_ThePausedMessageNamesTheResumeTimeInTheClocksLocalTimeWithItsOffset(t *testing.T) {
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	r, view, session := limitedRig(t)
	r.env.mu.Lock()
	r.env.now = r.env.now.In(santiago)
	r.env.mu.Unlock()
	resumes := r.env.at().Add(time.Hour + 7*time.Second)

	r.hitLimit(t, view, session, time.Hour)
	_, err = r.startOwned(t.Context(), run.StartInput{PersonaID: "jared", Prompt: "hi"})

	require.ErrorIs(t, err, run.ErrLanePaused)
	require.ErrorContains(t, err, "start again at "+resumes.In(santiago).Format("15:04")+" -0")
	require.NotContains(t, err.Error(), "+00:00")
}

func TestUsage_AWindowWithoutANumberIsNotAZeroAndNeverRaisesTheChip(t *testing.T) {
	r, _, session := limitedRig(t)
	soon := r.env.at().Add(time.Hour)

	session.emit(run.Status{Kind: run.StatusWindow, Window: "five_hour", NoUtilization: true, ResetsAt: soon})
	session.emit(run.Status{Kind: run.StatusWindow, Window: "seven_day", Utilization: 0, ResetsAt: soon})
	eventually.Until(t, func() bool {
		usage, err := r.svc.Usage(t.Context(), time.Time{})
		return err == nil && len(usage.Windows) == 2
	}, 5*time.Second, 5*time.Millisecond)

	usage, err := r.svc.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.False(t, usage.Chip)
	require.Equal(t, "five_hour", usage.Windows[0].Kind)
	require.True(t, usage.Windows[0].NoUtilization, "the CLI gave no number")
	require.False(t, usage.Windows[1].NoUtilization, "an explicit zero is a number")
}
