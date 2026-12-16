package domain_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func bashRequested(id, input string) domain.ToolRequested {
	return domain.ToolRequested{ToolUseID: id, Tool: "Bash", Input: input, InputHash: "raw-" + input, Verdict: domain.VerdictAllow, Tier: domain.TierT0}
}

func TestBreakerWatch_TwoBashCallsWithTheSameCommandAndDifferentDescriptionsAreTheSameCall(t *testing.T) {
	var watch domain.BreakerWatch
	var trip domain.BreakerTrip
	for i := range 5 {
		input := fmt.Sprintf(`{"command":"go test ./...","description":"try number %d"}`, i)
		watch, trip = watch.Observe(bashRequested(fmt.Sprint("t", i), input))
	}

	require.Equal(t, domain.BreakerSteer, trip.Action)
	require.Equal(t, 5, trip.Count)
}

func TestBreakerWatch_ASpaceAroundTheCommandDoesNotMakeAnotherCallButAnotherCommandDoes(t *testing.T) {
	var watch domain.BreakerWatch
	var trip domain.BreakerTrip
	for i, input := range []string{`{"command":"ls"}`, `{"command":" ls "}`, `{"command":"ls\n"}`, `{"command":"ls","timeout":5}`, `{"command":"ls"}`} {
		watch, trip = watch.Observe(bashRequested(fmt.Sprint("t", i), input))
	}
	require.Equal(t, domain.BreakerSteer, trip.Action)

	var other domain.BreakerWatch
	for i, command := range []string{"ls", "ls -a", "ls", "ls -a", "ls"} {
		other, trip = other.Observe(bashRequested(fmt.Sprint("u", i), fmt.Sprintf(`{"command":%q}`, command)))
	}
	require.Equal(t, domain.BreakerNone, trip.Action)
}

func TestBreakerWatch_ABashInputThatIsNotJSONFallsBackToTheRawHash(t *testing.T) {
	var watch domain.BreakerWatch
	var trip domain.BreakerTrip
	for i := range 5 {
		watch, trip = watch.Observe(domain.ToolRequested{ToolUseID: fmt.Sprint("t", i), Tool: "Bash", Input: `{"command": "trunc`, InputHash: "same", Verdict: domain.VerdictAllow, Tier: domain.TierT0})
	}

	require.Equal(t, domain.BreakerSteer, trip.Action)
}

func TestAgentBlockReason_NeverLetsAnAgentWriteAnEngineStop(t *testing.T) {
	require.Equal(t, "Blocked: x", domain.AgentBlockReason("Stopped: x"))
	require.Equal(t, "Blocked: x", domain.AgentBlockReason("  Stopped: x"))
	require.Equal(t, "the key is missing", domain.AgentBlockReason("the key is missing"))
	require.Equal(t, "it Stopped: here", domain.AgentBlockReason("it Stopped: here"))
	require.True(t, domain.StoppedByEngine(domain.BreakerTrip{Detail: "x"}.StopReason()))
}
