package domain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type script struct {
	t     *testing.T
	watch domain.BreakerWatch
	trips []domain.BreakerTrip
	next  int
	last  string
}

func newScript(t *testing.T) *script { return &script{t: t} }

func (s *script) feed(e domain.Event) domain.BreakerTrip {
	var trip domain.BreakerTrip
	s.watch, trip = s.watch.Observe(e)
	s.trips = append(s.trips, trip)
	return trip
}

func (s *script) request(tool, input string) domain.BreakerTrip {
	s.next++
	s.last = fmt.Sprint("toolu_", s.next)
	return s.feed(domain.ToolRequested{ToolUseID: s.last, Tool: tool, InputHash: input, Verdict: domain.VerdictAllow, Tier: domain.TierT0})
}

func (s *script) requestAs(tool, input string, verdict domain.Verdict, tier domain.Tier) domain.BreakerTrip {
	s.next++
	s.last = fmt.Sprint("toolu_", s.next)
	return s.feed(domain.ToolRequested{ToolUseID: s.last, Tool: tool, InputHash: input, Verdict: verdict, Tier: tier})
}

func (s *script) finish(failed bool) domain.BreakerTrip {
	return s.feed(domain.ToolCompleted{ToolUseID: s.last, IsError: failed})
}

func (s *script) run(tool, input string, failed bool) (domain.BreakerTrip, domain.BreakerTrip) {
	asked := s.request(tool, input)
	return asked, s.finish(failed)
}

func (s *script) repeat(n int, tool, input string) []domain.BreakerAction {
	actions := make([]domain.BreakerAction, 0, n)
	for range n {
		actions = append(actions, s.request(tool, input).Action)
		s.finish(false)
	}
	return actions
}

func (s *script) anyTripped() bool {
	for _, trip := range s.trips {
		if trip.Tripped() {
			return true
		}
	}
	return false
}

func TestBreakerWatch_ThePolicyRefusesTheFifthToTheSeventhIdenticalCallWithTheSteerAndTheEighthStopsTheRun(t *testing.T) {
	s := newScript(t)
	var trips []domain.BreakerTrip
	for range 9 {
		trips = append(trips, s.request("Bash", "h1"))
	}

	actions := []domain.BreakerAction{}
	for _, trip := range trips {
		actions = append(actions, trip.Action)
	}
	require.Equal(t, []domain.BreakerAction{
		domain.BreakerNone, domain.BreakerNone, domain.BreakerNone, domain.BreakerNone,
		domain.BreakerSteer, domain.BreakerSteer, domain.BreakerSteer,
		domain.BreakerStop, domain.BreakerStop,
	}, actions)
	require.Equal(t, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerSteer, Tool: "Bash", Count: 5, Detail: "repeated the same call 5 times"}, trips[4])
	require.Equal(t, 7, trips[6].Count)
	require.Equal(t, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Bash", Count: 8, Detail: "repeated the same call 8 times"}, trips[7])
	require.Equal(t, "Stopped: repeated the same call 8 times", trips[7].StopReason())
	require.Equal(t, "Stopped: repeated the same call 8 times. This run is being stopped.", trips[7].RefusalText())
	require.Equal(t, "You have made this exact call 5 times with the same arguments; do not repeat it. Change approach: use the output you already have or try something different, and if you are stuck say plainly what is stopping you.", trips[4].RefusalText())
}

func TestBreakerWatch_TheSteerNamesTheRealCount(t *testing.T) {
	s := newScript(t)
	for range 14 {
		s.request("Read", "a.go")
	}

	trip := s.request("Read", "a.go")

	require.Equal(t, domain.BreakerSteer, trip.Action)
	require.Contains(t, trip.SteerText(), "this exact call 15 times")
}

func TestBreakerWatch_TheCountIsPerToolAndArgumentsNotConsecutive(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.request("Bash", "same")
		s.request("Bash", "other")
	}

	require.Equal(t, domain.BreakerSteer, s.request("Bash", "same").Action, "the fifth identical call counts although calls with other arguments came between")
}

func TestBreakerWatch_ADifferentToolOrDifferentArgumentsCountSeparately(t *testing.T) {
	s := newScript(t)
	for i := range 7 {
		s.request("Bash", fmt.Sprint("args-", i))
		s.request("WebSearch", "pattern")
		s.request("Bash", "a")
	}
	require.False(t, s.anyTripped() && s.trips[len(s.trips)-1].Action == domain.BreakerStop)

	same := newScript(t)
	same.repeat(4, "Bash", "h")
	require.Equal(t, domain.BreakerNone, same.request("WebSearch", "h").Action, "the same hash under another tool is another call")
}

func TestBreakerWatch_ReadingToolsGetThreeTimesTheThresholds(t *testing.T) {
	for _, tool := range []string{"Read", "Grep", "Glob"} {
		t.Run(tool, func(t *testing.T) {
			s := newScript(t)
			var trips []domain.BreakerTrip
			for range 24 {
				trips = append(trips, s.request(tool, "h"))
			}

			require.Equal(t, domain.BreakerNone, trips[13].Action)
			require.Equal(t, domain.BreakerSteer, trips[14].Action)
			require.Equal(t, domain.BreakerSteer, trips[22].Action)
			require.Equal(t, domain.BreakerStop, trips[23].Action)
			require.Equal(t, 24, trips[23].Count)
		})
	}
}

func TestBreakerWatch_TheGatewayToolsOfTheEngineAreNeverCounted(t *testing.T) {
	s := newScript(t)

	s.repeat(30, domain.GatewayToolPrefix+"work_note", "h")

	require.False(t, s.anyTripped())
}

func TestBreakerWatch_AnEditOrWriteClearsTheCountsOfTheOtherCallsButNotTheCountsOfEditsAndWrites(t *testing.T) {
	for _, tool := range []string{"Edit", "Write"} {
		t.Run(tool, func(t *testing.T) {
			s := newScript(t)
			s.repeat(4, "Bash", "go test")
			s.request(tool, "patch-1")

			require.Equal(t, domain.BreakerNone, s.request("Bash", "go test").Action, "the first test run after a change")
			require.Equal(t, []domain.BreakerAction{domain.BreakerNone, domain.BreakerNone, domain.BreakerNone, domain.BreakerSteer}, s.repeat(4, "Bash", "go test"), "five test runs since the change")
		})
	}
}

func TestBreakerWatch_TheSameEditRepeatedEightTimesStopsAndSoDoesFlippingBetweenTwoPatches(t *testing.T) {
	same := newScript(t)
	require.Equal(t, domain.BreakerStop, func() domain.BreakerAction {
		var last domain.BreakerAction
		for range 8 {
			last = same.request("Edit", "patch-1").Action
		}
		return last
	}())

	flip := newScript(t)
	var stopped int
	for i := 1; i <= 20 && stopped == 0; i++ {
		if flip.request("Edit", "patch-1").Action == domain.BreakerStop {
			stopped = i
		}
		flip.repeat(1, "Bash", "go test")
		if flip.request("Edit", "patch-2").Action == domain.BreakerStop {
			stopped = i
		}
		flip.repeat(1, "Bash", "go test")
	}
	require.Equal(t, 8, stopped, "the eighth repeat of one patch trips although a test run and another patch came between every pair")
}

func TestBreakerWatch_AReadDoesNotClearTheCountsOfTheOtherCalls(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.request("Bash", "git status")
		s.request("Read", "a.go")
	}

	require.Equal(t, domain.BreakerSteer, s.request("Bash", "git status").Action)
}

func TestBreakerWatch_APolicyDeniedCallIsNotARepeatedCallAndAnAskedOneIs(t *testing.T) {
	denied := newScript(t)
	for range 10 {
		denied.requestAs("Bash", "h", domain.VerdictDeny, domain.TierT4)
	}
	require.False(t, denied.anyTripped())

	asked := newScript(t)
	var last domain.BreakerTrip
	for range 5 {
		last = asked.requestAs("Bash", "h", domain.VerdictAsk, domain.TierT2)
	}
	require.Equal(t, domain.BreakerSteer, last.Action)
}

func TestBreakerWatch_FiveIdenticalFailedCallsInARowStopTheRunWhenThePolicyHasNotRefusedThemFirst(t *testing.T) {
	s := newScript(t)
	var trips []domain.BreakerTrip
	for range 6 {
		_, done := s.run("Read", "missing.go", true)
		trips = append(trips, done)
	}

	require.Equal(t, domain.BreakerNone, trips[3].Action)
	require.Equal(t, domain.BreakerTrip{Breaker: domain.BreakerToolFailure, Action: domain.BreakerStop, Count: 5, Detail: "5 identical tool calls failed or were refused in a row"}, trips[4])
	require.Equal(t, "Stopped: 5 identical tool calls failed or were refused in a row", trips[4].StopReason())
}

func TestBreakerWatch_AnIdenticalFailingBashCallIsSteeredAtTheFifthTimeBeforeItCanCountAsAFifthFailure(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.run("Bash", "make", true)
	}

	asked, done := s.run("Bash", "make", true)

	require.Equal(t, domain.BreakerSteer, asked.Action)
	require.False(t, done.Tripped())
}

func TestBreakerWatch_ABrokenBuildThenDifferentFailingDiagnosticsDoesNotStopTheRun(t *testing.T) {
	s := newScript(t)
	for _, command := range []string{"go build ./...", "go vet ./...", "go test ./a", "go test ./b", "cat out.log", "ls build"} {
		s.run("Bash", command, true)
	}

	require.False(t, s.anyTripped())
}

func TestBreakerWatch_TenFailedCallsInARowStopTheRunWhateverTheyWere(t *testing.T) {
	s := newScript(t)
	var trips []domain.BreakerTrip
	for i := range 11 {
		_, done := s.run("Bash", fmt.Sprint("step-", i), true)
		trips = append(trips, done)
	}

	require.Equal(t, domain.BreakerNone, trips[8].Action)
	require.Equal(t, domain.BreakerTrip{Breaker: domain.BreakerToolFailure, Action: domain.BreakerStop, Count: 10, Detail: "10 tool calls failed or were refused in a row"}, trips[9])
}

func TestBreakerWatch_ASuccessfulCallBetweenFailuresStartsTheCountsOver(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.run("Read", "missing.go", true)
	}
	s.run("Bash", "ls", false)
	for range 4 {
		s.run("Read", "missing.go", true)
	}
	require.False(t, s.anyTripped())

	_, done := s.run("Read", "missing.go", true)
	require.Equal(t, domain.BreakerStop, done.Action)

	mixed := newScript(t)
	for i := range 9 {
		mixed.run("Bash", fmt.Sprint("step-", i), true)
	}
	mixed.run("Read", "a.go", false)
	for i := range 9 {
		mixed.run("Bash", fmt.Sprint("again-", i), true)
	}
	require.False(t, mixed.anyTripped())
}

func TestBreakerWatch_ACallTheBreakerRefusedIsNeitherAFailureNorASuccess(t *testing.T) {
	s := newScript(t)
	for range 4 {
		s.run("Bash", "make", true)
	}
	s.request("Bash", "make")
	require.Equal(t, domain.BreakerSteer, s.trips[len(s.trips)-1].Action)

	done := s.finish(true)

	require.False(t, done.Tripped(), "the refusal of the fifth call is the steer itself, not a fifth failure")
	s.run("Bash", "make", true)
	require.Equal(t, domain.BreakerNone, s.trips[len(s.trips)-1].Action, "the count of identical failures went on from four")
}

func TestBreakerWatch_AResultWhoseRequestWasNeverSeenCountsOnlyTowardTheTenInARow(t *testing.T) {
	s := newScript(t)
	var trips []domain.BreakerTrip
	for range 10 {
		trips = append(trips, s.feed(domain.ToolCompleted{ToolUseID: "unknown", IsError: true}))
	}

	require.Equal(t, domain.BreakerNone, trips[8].Action)
	require.Equal(t, domain.BreakerStop, trips[9].Action)
}

func TestBreakerWatch_DenialsAloneNeverTripAndNeverFreeze(t *testing.T) {
	s := newScript(t)
	for range 6 {
		s.requestAs("Bash", "rc", domain.VerdictDeny, domain.TierT4)
		s.requestAs("Read", "x", domain.VerdictDeny, domain.TierT4)
		s.requestAs("Bash", fmt.Sprint("asks-", len(s.trips)), domain.VerdictAsk, domain.TierT2)
	}
	for _, path := range []string{"/data/scv/run/ui-token", "/home/me/.ssh/id_rsa", "/home/me/.aws/credentials", "/data/scv/scv.db"} {
		s.requestAs("Read", path, domain.VerdictDeny, domain.TierT4)
	}

	require.False(t, s.anyTripped())
}

func TestBreakerWatch_TheCountersDoNotDisturbEachOther(t *testing.T) {
	s := newScript(t)
	for i := range 4 {
		s.run("Bash", fmt.Sprint("fails-", i), true)
	}
	s.requestAs("Read", "x", domain.VerdictDeny, domain.TierT4)
	s.requestAs("Read", "y", domain.VerdictDeny, domain.TierT4)
	s.repeat(4, "Bash", "h")
	require.False(t, s.anyTripped())

	require.Equal(t, domain.BreakerSteer, s.request("Bash", "h").Action)
}

func TestBreakerWatch_ANewIntentClearsTheLoopAndFailureCounts(t *testing.T) {
	s := newScript(t)
	s.repeat(7, "Bash", "go test")
	for i := range 9 {
		s.run("Bash", fmt.Sprint("fails-", i), true)
	}
	s.watch = s.watch.Fresh()

	require.Equal(t, domain.BreakerNone, s.request("Bash", "go test").Action)
	require.Equal(t, domain.BreakerNone, s.run2("Bash", "fails-9").Action)
}

func (s *script) run2(tool, input string) domain.BreakerTrip {
	s.request(tool, input)
	return s.finish(true)
}

func TestBreakerWatch_EventsItDoesNotWatchChangeNothing(t *testing.T) {
	s := newScript(t)

	for _, e := range []domain.Event{domain.RunMessage{Text: "hi"}, domain.RunBreakerTripped{}, domain.RunTurnCompleted{}} {
		require.False(t, s.feed(e).Tripped())
	}

	require.Equal(t, domain.BreakerSteer, func() domain.BreakerAction {
		s.repeat(4, "Bash", "h")
		return s.request("Bash", "h").Action
	}())
}

func TestBreakerTrip_ANoActionIsNotTripped(t *testing.T) {
	require.False(t, domain.BreakerTrip{}.Tripped())
	require.True(t, domain.BreakerTrip{Action: domain.BreakerSteer}.Tripped())
}

func TestStoppedByEngine_RecognisesTheBlockerTheEngineWrites(t *testing.T) {
	require.True(t, domain.StoppedByEngine(domain.BreakerTrip{Detail: "x"}.StopReason()))
	require.False(t, domain.StoppedByEngine("the API key is missing"))
}

func TestRunBreakerTripped_TheRunBuildsTheEventFromTheTrip(t *testing.T) {
	r := mustRun(t)
	trip := domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Read", Count: 24, Detail: "repeated the same call 24 times"}

	event := r.BreakerTripped(trip, false, at)

	require.Equal(t, "run.breaker_tripped", event.EventName())
	require.Equal(t, domain.RunBreakerTripped{RunScope: domain.RunScope{RunID: r.ID()}, Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Read", Count: 24, Detail: "repeated the same call 24 times", At: at}, event)
}
