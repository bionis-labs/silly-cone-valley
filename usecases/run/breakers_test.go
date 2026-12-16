package run_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type breakerObserver struct {
	recordingObserver
	mu    sync.Mutex
	trips []domain.BreakerTrip
}

func (o *breakerObserver) RunBreakerTripped(_ domain.RunID, trip domain.BreakerTrip) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.trips = append(o.trips, trip)
}

func (o *breakerObserver) tripped() []domain.BreakerTrip {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]domain.BreakerTrip(nil), o.trips...)
}

type caller struct {
	t        *testing.T
	r        *rig
	session  *fakeSession
	runID    string
	next     int
	asked    int
	finished int
	lastID   string
}

func (c *caller) call(tool string, input []byte) run.Decision {
	c.t.Helper()
	c.next++
	c.asked++
	c.lastID = fmt.Sprintf("toolu_%s_%d", c.runID[:4], c.next)
	decision, err := c.session.spec.Controller.Decide(c.t.Context(), run.ToolRequest{SessionID: c.runID, ToolUseID: c.lastID, Tool: tool, Input: input})
	require.NoError(c.t, err)
	return decision
}

func (c *caller) bash(command string) run.Decision { return c.call("Bash", bashInput(command)) }

func (c *caller) read(path string) run.Decision {
	return c.call("Read", []byte(fmt.Sprintf(`{"file_path":%q}`, path)))
}

func (c *caller) repeat(n int, command string) []run.Decision {
	c.t.Helper()
	decisions := make([]run.Decision, 0, n)
	for range n {
		decisions = append(decisions, c.bash(command))
	}
	return decisions
}

func (c *caller) finish(isError bool) {
	c.finished++
	c.session.emit(run.ToolCompleted{ToolUseID: c.lastID, IsError: isError, Size: 10})
}

func (c *caller) settle() {
	c.t.Helper()
	c.r.waitForCount(c.t, c.runID, "tool.requested", c.asked)
	c.r.waitForCount(c.t, c.runID, "tool.completed", c.finished)
	c.bash(fmt.Sprint("settle-", c.next))
	c.r.waitForCount(c.t, c.runID, "tool.requested", c.asked)
}

func (r *rig) waitForCount(t *testing.T, id, name string, want int) {
	t.Helper()
	eventually.Until(t, func() bool {
		n := 0
		for _, got := range r.names(t, id) {
			if got == name {
				n++
			}
		}
		return n >= want
	}, 5*time.Second, 5*time.Millisecond, "%d %s events", want, name)
}

func (r *rig) trips(t *testing.T, id string) []domain.RunBreakerTripped {
	t.Helper()
	return eventsOf[domain.RunBreakerTripped](r.history(t, id))
}

func tripActions(trips []domain.RunBreakerTripped) []domain.BreakerAction {
	actions := make([]domain.BreakerAction, len(trips))
	for i, trip := range trips {
		actions[i] = trip.Action
	}
	return actions
}

func refusedWithSteer(d run.Decision, count int) bool {
	return d.Verdict == run.VerdictDeny && strings.Contains(d.Reason, fmt.Sprintf("this exact call %d times", count))
}

func (r *rig) chat(t *testing.T) *caller {
	t.Helper()
	view, session := r.goLive(t, "erlich")
	return &caller{t: t, r: r, session: session, runID: view.ID}
}

func (r *rig) taskRun(t *testing.T, observer run.Observer, tools ...string) *caller {
	t.Helper()
	r.svc.WithObserver(observer)
	req := startRequest()
	req.RunID = r.env.NewID()
	req.Task.Tools = tools
	req.Task.Regular = tools == nil
	view, err := r.svc.StartIn(t.Context(), req)
	require.NoError(t, err)
	session := r.rt.last()
	session.emit(run.SessionStarted{SessionID: view.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	r.waitFor(t, view.ID, func(v run.RunView) bool { return v.State == "live" })
	return &caller{t: t, r: r, session: session, runID: view.ID}
}

func TestBreakers_TheFirstFourIdenticalCallsRunTheFifthToTheSeventhAreRefusedWithTheSteerAndTheEighthIsRefusedAndStopsTheRun(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	decisions := c.repeat(8, "go test ./...")

	for _, d := range decisions[:4] {
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict)
	}
	for i, d := range decisions[4:7] {
		require.True(t, refusedWithSteer(d, 5+i), d.Reason)
	}
	require.Equal(t, run.VerdictDeny, decisions[7].Verdict)
	require.Equal(t, "Stopped: repeated the same call 8 times. This run is being stopped.", decisions[7].Reason)
	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	r.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
	require.Equal(t, []domain.BreakerAction{domain.BreakerSteer, domain.BreakerSteer, domain.BreakerSteer, domain.BreakerStop}, tripActions(r.trips(t, c.runID)))
	require.Equal(t, "Stopped: repeated the same call 8 times", observer.tripped()[0].StopReason())
	for _, sent := range c.session.sentTexts() {
		require.NotContains(t, sent, "exact call", "the steer travels in the answer to the call, not as a message into the session")
	}
}

func TestBreakers_TheFourthCallChangesNothingAndTheFifthWritesTheSteerEventWithTheCount(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)

	c.repeat(4, "go test ./...")
	c.settle()
	require.Empty(t, r.trips(t, c.runID))

	d := c.bash("go test ./...")

	require.True(t, refusedWithSteer(d, 5), d.Reason)
	trips := r.trips(t, c.runID)
	require.Len(t, trips, 1)
	require.Equal(t, domain.RunBreakerTripped{RunScope: domain.RunScope{RunID: domain.RunID(c.runID)}, Breaker: domain.BreakerToolLoop, Action: domain.BreakerSteer, Tool: "Bash", Count: 5, Detail: "repeated the same call 5 times", Enforced: true, At: trips[0].At}, trips[0])
}

func TestBreakers_ASteerIsGivenAgainAfterAnEditAndTheCountsCameBackToFive(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(5, "go test ./...")

	c.call("Edit", []byte(`{"file_path":"README.md","old_string":"a","new_string":"b"}`))
	decisions := c.repeat(5, "go test ./...")

	require.Equal(t, run.VerdictLeftToRuntime, decisions[3].Verdict)
	require.True(t, refusedWithSteer(decisions[4], 5), decisions[4].Reason)
}

func TestBreakers_TheEighthIdenticalCallInterruptsAChatRunAndLeavesItLiveForTheOwner(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)

	c.repeat(8, "git status")
	c.settle()

	eventually.Until(t, func() bool { return c.session.interrupts() == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, []domain.BreakerAction{domain.BreakerSteer, domain.BreakerSteer, domain.BreakerSteer, domain.BreakerStop}, tripActions(r.trips(t, c.runID)))
	require.Equal(t, "live", r.view(t, c.runID).State)
	c.repeat(2, "git status")
	c.settle()
	require.Len(t, r.trips(t, c.runID), 4, "a stop is recorded once")
	require.Equal(t, 1, c.session.interrupts())
}

func TestBreakers_AnOwnersMessageIsNewIntentSoTheSameCommandCanStopTheRunAgain(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(8, "go test ./...")
	eventually.Until(t, func() bool { return c.session.interrupts() == 1 }, 5*time.Second, 5*time.Millisecond)

	require.NoError(t, r.svc.Send(t.Context(), c.runID, "run the tests again"))
	decisions := c.repeat(8, "go test ./...")
	c.settle()

	for _, d := range decisions[:4] {
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict, "the count started again with the owner's message")
	}
	eventually.Until(t, func() bool { return c.session.interrupts() == 2 }, 5*time.Second, 5*time.Millisecond)
	stops := 0
	for _, a := range tripActions(r.trips(t, c.runID)) {
		if a == domain.BreakerStop {
			stops++
		}
	}
	require.Equal(t, 2, stops)
}

func TestBreakers_AnOwnerWhoAsksForTheTestsInEveryTurnIsNeverTripped(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)

	for turn := range 12 {
		require.NoError(t, r.svc.Send(t.Context(), c.runID, fmt.Sprint("run the tests, again, number ", turn)))
		d := c.bash("go test ./...")
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict, "turn %d", turn)
		c.finish(false)
	}
	c.settle()

	require.Empty(t, r.trips(t, c.runID))
	require.Zero(t, c.session.interrupts())
}

func TestBreakers_TheEighthIdenticalCallOfATaskRunIsHandedToTheObserverAndEndsTheRun(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	c.repeat(8, "git status")

	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	r.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
	trip := observer.tripped()[0]
	require.Equal(t, domain.BreakerStop, trip.Action)
	require.Equal(t, "Stopped: repeated the same call 8 times", trip.StopReason())
	require.Contains(t, r.names(t, c.runID), "run.breaker_tripped")
}

func TestBreakers_TenFailedCallsInARowOrFiveIdenticalOnesStopTheRunAndASuccessInBetweenResetsTheCounts(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	for i := range 9 {
		c.bash(fmt.Sprint("fails-", i))
		c.finish(true)
	}
	c.bash("works")
	c.finish(false)
	for i := range 9 {
		c.bash(fmt.Sprint("fails-again-", i))
		c.finish(true)
	}
	c.settle()
	require.Empty(t, observer.tripped(), "nine, a success, nine: never ten in a row")

	c.bash("one more")
	c.finish(true)

	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, "Stopped: 10 tool calls failed or were refused in a row", observer.tripped()[0].StopReason())
	r.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
}

func TestBreakers_FiveIdenticalFailedReadsStopTheRun(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	for range 5 {
		c.read("/data/ws/task-1/missing.go")
		c.finish(true)
	}

	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, "Stopped: 5 identical tool calls failed or were refused in a row", observer.tripped()[0].StopReason())
}

func TestBreakers_ABrokenBuildAndFiveDifferentFailingDiagnosticsDoNotStopTheRun(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	for _, command := range []string{"go build ./...", "go vet ./...", "go test ./a", "go test ./b", "cat build.log", "ls out"} {
		c.bash(command)
		c.finish(true)
	}
	c.settle()

	require.Empty(t, observer.tripped())
	require.Equal(t, "live", r.view(t, c.runID).State)
}

func TestBreakers_TheRefusalOfASteeredCallIsNotAFailureThatCountsTowardAStop(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)
	for range 4 {
		c.bash("make")
		c.finish(true)
	}

	d := c.bash("make")
	c.finish(true)
	c.settle()

	require.True(t, refusedWithSteer(d, 5), d.Reason)
	require.Empty(t, observer.tripped())
}

func TestBreakers_ARestrictedRunThatAsksForAToolItWasNotGivenIsRefusedButNotCountedAsAnAttempt(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer, "Read")

	for _, tool := range []string{"Bash", "Write", "WebFetch", "Edit", "Bash"} {
		d := c.call(tool, []byte(`{"command":"ls","file_path":"a","url":"https://example.org/"}`))
		require.Equal(t, run.VerdictDeny, d.Verdict, tool)
		require.Contains(t, d.Reason, "started without the tool")
	}
	c.settle()

	require.Empty(t, observer.tripped())
}

func TestBreakers_ALongRunOfManyDifferentCallsIsNeverTouched(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	for i := range 120 {
		d := c.bash(fmt.Sprint("step ", i))
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict)
		c.finish(i%7 == 0)
	}
	c.settle()

	require.Empty(t, r.trips(t, c.runID))
	require.Empty(t, observer.tripped())
	require.Equal(t, "live", r.view(t, c.runID).State)
}

func TestBreakers_ARunWithNoToolsThatCallsNoneIsUntouched(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	r.svc.WithObserver(observer)
	started, err := r.svc.StartIn(t.Context(), run.StartInRequest{RunID: r.env.NewID(), PersonaID: "erlich", Workspace: "/data/ws/lede-9", Prompt: "one sentence", Detached: true, Task: run.TaskRun{Tools: []string{}}})
	require.NoError(t, err)
	session := r.rt.last()

	session.emit(run.SessionStarted{SessionID: started.ID, Tools: []string{}, PermissionMode: "default"}, run.Message{Role: "assistant", Text: "one sentence"}, run.TurnCompleted{TerminalReason: "completed"})

	r.waitFor(t, started.ID, func(v run.RunView) bool { return v.State == "live" && !v.TurnRunning })
	require.Empty(t, r.trips(t, started.ID))
	require.Empty(t, observer.tripped())
}

func TestBreakers_WithTheEscapeHatchTheTripsAreRecordedAsNotEnforcedAndNothingIsRefusedOrStopped(t *testing.T) {
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{NoBreakers: true} }})
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	decisions := c.repeat(9, "git status")
	for range 5 {
		c.read("/data/ws/task-1/missing.go")
		c.finish(true)
	}
	c.settle()

	for _, d := range decisions {
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict)
	}
	eventually.Until(t, func() bool { return len(r.trips(t, c.runID)) == 5 }, 5*time.Second, 5*time.Millisecond)
	for _, trip := range r.trips(t, c.runID) {
		require.False(t, trip.Enforced)
	}
	require.Empty(t, observer.tripped())
	require.Equal(t, "live", r.view(t, c.runID).State)
}

func TestBreakers_SwitchedOffWhileARunIsLiveItsNextTripIsNotEnforced(t *testing.T) {
	var off atomic.Bool
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{NoBreakers: off.Load()} }})
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)

	off.Store(true)
	decisions := c.repeat(9, "git status")
	c.settle()

	for _, d := range decisions {
		require.Equal(t, run.VerdictLeftToRuntime, d.Verdict)
	}
	require.Empty(t, observer.tripped())
	require.Equal(t, "live", r.view(t, c.runID).State)
}

func TestBreakers_SwitchedOnAfterALoggedStopTheNextIdenticalCallIsRefusedAndStopsTheRun(t *testing.T) {
	var off atomic.Bool
	off.Store(true)
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{NoBreakers: off.Load()} }})
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)
	c.repeat(9, "git status")
	c.settle()
	require.Empty(t, observer.tripped())

	off.Store(false)
	after := c.bash("git status")

	require.Equal(t, run.VerdictDeny, after.Verdict)
	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	r.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
	var stops []bool
	for _, trip := range r.trips(t, c.runID) {
		if trip.Action == domain.BreakerStop {
			stops = append(stops, trip.Enforced)
		}
	}
	require.Equal(t, []bool{false, true}, stops, "the stop logged while off, then the stop that ends the run")
}

func TestBreakers_SwitchedOnAfterALoggedErrorStormTheNextFailedCallStopsTheRun(t *testing.T) {
	var off atomic.Bool
	off.Store(true)
	r := newRigWith(t, run.Settings{StartGap: time.Nanosecond, Live: func() domain.LiveSettings { return domain.LiveSettings{NoBreakers: off.Load()} }})
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)
	for i := range 10 {
		c.bash(fmt.Sprint("fails-", i))
		c.finish(true)
	}
	c.settle()
	eventually.Until(t, func() bool { return len(r.trips(t, c.runID)) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.False(t, r.trips(t, c.runID)[0].Enforced)

	off.Store(false)
	c.bash("fails-once-more")
	c.finish(true)

	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, domain.BreakerToolFailure, observer.tripped()[0].Breaker)
	r.waitFor(t, c.runID, func(v run.RunView) bool { return v.State == "ended" })
}

func TestBreakers_AResumedRunKeepsItsCountsSoTheCallsAfterTheRestartAreStillRefusedAndTheEighthStops(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(5, "go test ./...")
	c.settle()
	require.NoError(t, r.svc.Drain(t.Context()))

	resumed := r.resumedChat(t, c)
	decisions := resumed.repeat(3, "go test ./...")

	require.True(t, refusedWithSteer(decisions[0], 6), decisions[0].Reason)
	require.True(t, refusedWithSteer(decisions[1], 7), decisions[1].Reason)
	require.Equal(t, run.VerdictDeny, decisions[2].Verdict)
	require.Contains(t, decisions[2].Reason, "Stopped: repeated the same call 8 times")
	eventually.Until(t, func() bool { return resumed.session.interrupts() == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, "live", r.view(t, c.runID).State, "a resumed chat run is still a chat run: its turn is interrupted and the owner can answer")
}

func TestBreakers_TheCountsOfAChatRunSurviveARestartExactlyBecauseTheOwnersMessagesAreReplayed(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(4, "git status")
	require.NoError(t, r.svc.Send(t.Context(), c.runID, "and again"))
	c.repeat(3, "git status")
	c.session.emit(run.Message{Role: "assistant", Text: "the status is clean"})
	c.settle()
	r.waitForCount(t, c.runID, "run.message", 3)
	require.NoError(t, r.svc.Drain(t.Context()))

	resumed := r.resumedChat(t, c)
	first := resumed.bash("git status")
	second := resumed.bash("git status")

	require.Equal(t, run.VerdictLeftToRuntime, first.Verdict, "three since the owner's last message and one more is the fourth")
	require.True(t, refusedWithSteer(second, 5), second.Reason)
}

func TestBreakers_AfterAStopEveryCallOfAChatRunIsRefusedUntilTheOwnerWrites(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(8, "git status")
	eventually.Until(t, func() bool { return c.session.interrupts() == 1 }, 5*time.Second, 5*time.Millisecond)

	for _, command := range []string{"git status", "ls", "go build ./..."} {
		d := c.bash(command)
		require.Equal(t, run.VerdictDeny, d.Verdict, command)
		require.Contains(t, d.Reason, "Stopped: repeated the same call 8 times")
	}
	require.NoError(t, r.svc.Send(t.Context(), c.runID, "carry on"))

	require.Equal(t, run.VerdictLeftToRuntime, c.bash("ls").Verdict)
	require.Equal(t, run.VerdictLeftToRuntime, c.bash("git status").Verdict)
}

func TestBreakers_ADecisionWithoutAnAnswerFromTheActorIsAnErrorSoTheHookDenies(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	for i := range 40 {
		_, err := c.session.spec.Controller.Decide(cancelled, run.ToolRequest{SessionID: c.runID, ToolUseID: fmt.Sprint("toolu_gone_", i), Tool: "Bash", Input: bashInput("ls")})
		require.ErrorIs(t, err, context.Canceled, "call %d", i)
	}
	require.Equal(t, run.VerdictLeftToRuntime, c.bash("ls").Verdict)
	require.Equal(t, 1, countNamed(r.names(t, c.runID), "tool.requested"), "a call whose caller already gave up is not written down")
	var err error

	require.NoError(t, r.svc.Stop(t.Context(), c.runID))
	_, err = c.session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: c.runID, ToolUseID: "toolu_late", Tool: "Bash", Input: bashInput("ls")})
	require.Error(t, err, "a run that has ended answers nothing, so nothing is allowed")
}

func (r *rig) resumedChat(t *testing.T, c *caller) *caller {
	t.Helper()
	next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond, EngineRoot: "/data", Home: "/home/me"}).WithTaskRuns(chatClaim(c.runID))
	_, err := next.Resume(t.Context(), c.runID)
	require.NoError(t, err)
	again := r.rt.last()
	t.Cleanup(func() { again.crash(0); next.Wait() })
	again.emit(run.SessionStarted{SessionID: again.spec.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	return &caller{t: t, r: r, session: again, runID: c.runID, next: c.next, asked: c.asked, finished: c.finished}
}

func (r *rig) resumedTaskRun(t *testing.T, c *caller, observer run.Observer) *caller {
	t.Helper()
	require.NoError(t, r.svc.Drain(t.Context()))
	tasks := &fakeTaskRuns{known: map[domain.RunID]run.TaskRun{domain.RunID(c.runID): {Regular: true}}}
	next := run.New(r.store, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond, EngineRoot: "/data", Home: "/home/me"}).WithObserver(observer).WithTaskRuns(tasks)
	_, err := next.Resume(t.Context(), c.runID)
	require.NoError(t, err)
	again := r.rt.last()
	t.Cleanup(func() { again.crash(0); next.Wait() })
	again.emit(run.SessionStarted{SessionID: again.spec.ID, Tools: []string{"Read"}, PermissionMode: "default"})
	return &caller{t: t, r: r, session: again, runID: c.runID, next: c.next, asked: c.asked, finished: c.finished}
}

func TestBreakers_AResumedRunStillCountsItsIdenticalFailedCalls(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)
	for range 4 {
		c.read("/data/ws/task-1/missing.go")
		c.finish(true)
	}
	r.waitForCount(t, c.runID, "tool.completed", 4)
	resumed := r.resumedTaskRun(t, c, observer)
	require.Empty(t, observer.tripped())

	resumed.read("/data/ws/task-1/missing.go")
	resumed.finish(true)

	eventually.Until(t, func() bool { return len(observer.tripped()) == 1 }, 5*time.Second, 5*time.Millisecond)
	require.Equal(t, domain.BreakerToolFailure, observer.tripped()[0].Breaker, "four before the restart and one after")
}

type unreadableHistory struct {
	run.Repository
	fail bool
}

func (u *unreadableHistory) RunHistory(ctx context.Context, id domain.RunID, after uint64, limit int) ([]feed.Entry, error) {
	if u.fail {
		return nil, errors.New("the log is gone")
	}
	return u.Repository.RunHistory(ctx, id, after, limit)
}

func TestBreakers_AResumeThatCannotReadTheHistoryIsLoudAndTheRunStillWorks(t *testing.T) {
	r := newRig(t)
	c := r.chat(t)
	c.repeat(5, "go test ./...")
	c.settle()
	require.NoError(t, r.svc.Drain(t.Context()))
	blind := &unreadableHistory{Repository: r.store}
	next := run.New(blind, r.rt, r.ws, r.env).WithSettings(run.Settings{StartGap: time.Nanosecond, EngineRoot: "/data", Home: "/home/me"}).WithTaskRuns(chatClaim(c.runID))
	blind.fail = true

	_, err := next.Resume(t.Context(), c.runID)
	blind.fail = false

	require.NoError(t, err)
	again := r.rt.last()
	t.Cleanup(func() { again.crash(0); next.Wait() })
	trips := r.trips(t, c.runID)
	last := trips[len(trips)-1]
	require.Equal(t, domain.BreakerBlind, last.Breaker)
	require.Equal(t, domain.BreakerNone, last.Action)
	require.False(t, last.Enforced)
}

func TestBreakers_AfterAStopTheCallsOfATaskRunThatIsStillStoppingAreRefusedToo(t *testing.T) {
	r := newRig(t)
	observer := &breakerObserver{}
	c := r.taskRun(t, observer)
	c.repeat(8, "git status")

	d, err := c.session.spec.Controller.Decide(t.Context(), run.ToolRequest{SessionID: c.runID, ToolUseID: "toolu_after", Tool: "Bash", Input: bashInput("ls")})

	if err == nil {
		require.Equal(t, run.VerdictDeny, d.Verdict, "a different call during the stop is refused")
	}
}

type slowObserver struct {
	breakerObserver
	gate chan struct{}
}

func (o *slowObserver) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	<-o.gate
	o.breakerObserver.RunBreakerTripped(id, trip)
}

func TestBreakers_ADecisionThatTheActorCannotAnswerBeforeTheDeadlineIsAnErrorNotThePolicyAnswer(t *testing.T) {
	r := newRig(t)
	slow := &slowObserver{gate: make(chan struct{})}
	c := r.taskRun(t, slow)
	eighth := make(chan struct{})
	t.Cleanup(func() { close(slow.gate); <-eighth })
	c.repeat(7, "go test ./...")
	go func() {
		defer close(eighth)
		_, _ = c.session.spec.Controller.Decide(context.Background(), run.ToolRequest{SessionID: c.runID, ToolUseID: "toolu_eighth", Tool: "Bash", Input: bashInput("go test ./...")})
	}()
	r.waitForCount(t, c.runID, "run.breaker_tripped", 4)

	late, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := c.session.spec.Controller.Decide(late, run.ToolRequest{SessionID: c.runID, ToolUseID: "toolu_slow", Tool: "Bash", Input: bashInput("ls")})

	require.ErrorIs(t, err, context.DeadlineExceeded)
}
