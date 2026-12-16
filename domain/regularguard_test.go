package domain_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseToolCall_RefusesInputThatLacksThePathOfAWriteTool(t *testing.T) {
	for tool, input := range map[string]string{domain.ToolNotebookEdit: `{"cell":1}`, domain.ToolMultiEdit: `{}`} {
		_, err := domain.ParseToolCall(tool, []byte(input))
		require.Error(t, err, tool)
	}
}

func TestBreakerWatch_AnOrdinaryRefusalStillCountsTowardTheErrorStorm(t *testing.T) {
	var watch domain.BreakerWatch
	at := time.Now()
	tripped := false
	for i := range 12 {
		id := fmt.Sprintf("toolu_%d", i)
		var trip domain.BreakerTrip
		watch, _ = watch.Observe(domain.ToolRequested{ToolUseID: id, Tool: domain.ToolRead, Input: fmt.Sprint(`{"file_path":"/x`, i, `"}`), InputHash: fmt.Sprint("h", i), Verdict: domain.VerdictDeny, Tier: domain.TierT4, At: at})
		watch, trip = watch.Observe(domain.ToolCompleted{ToolUseID: id, IsError: true, At: at})
		tripped = tripped || trip.Tripped()
	}
	require.True(t, tripped)
}

func TestCheckRegularMessage_ClearAndResumeAreRefusedAndEveryOtherSlashCommandGoesThrough(t *testing.T) {
	for text, sentence := range map[string]string{
		"/clear": "/clear would move Claude", "  /CLEAR": "/clear would move Claude", "/clear\nthen more": "/clear would move Claude",
		"/resume": "/resume is not available here", "/resume abc": "/resume is not available here", "/Resume\tabc": "/resume is not available here",
	} {
		err := domain.CheckRegularMessage(text)

		require.ErrorIs(t, err, domain.ErrInvalid, text)
		require.ErrorContains(t, err, sentence, text)
		require.ErrorContains(t, err, "New conversation", text)
	}
	for _, text := range []string{"/compact now", "/review the diff", "/init", "/model\topus", "/mcp__x__prompt", "/a.b-c:d", "/clearly", "/resumes", "hello", "please run /clear for me", "/usr/bin/git is missing", ""} {
		require.NoError(t, domain.CheckRegularMessage(text), text)
	}
}

func TestSlashCommandOf_IsTheFirstWordInLowerCase(t *testing.T) {
	for text, want := range map[string]string{"/clear": domain.SlashClear, "  /Clear now": domain.SlashClear, "/RESUME\tx": domain.SlashResume, "/clear\nx": domain.SlashClear, "hello /clear": "hello"} {
		require.Equal(t, want, domain.SlashCommandOf(text), text)
	}
}
