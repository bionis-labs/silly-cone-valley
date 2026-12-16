package antigravitycli

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestQuotaWindows_TheGeminiRowsBecomeWindowsWithUsedFractionAndReset(t *testing.T) {
	text := "Gemini Models\tWeekly Limit Remaining\t99%\t2026-12-20T03:43:42Z\n" +
		"Gemini Models\tFive Hour Limit Remaining\t0%\t2026-12-13T13:43:42Z\n" +
		"Claude and GPT models\tWeekly Limit Remaining\t100%\t\n" +
		"Gemini Models\tOdd Limit Remaining\tfull\t\n"

	events := quotaWindows(text)

	require.Len(t, events, 2)
	weekly := events[0].(run.Status)
	require.Equal(t, run.StatusWindow, weekly.Kind)
	require.Equal(t, "antigravity_weekly", weekly.Window)
	require.InDelta(t, 0.01, weekly.Utilization, 1e-9)
	require.Equal(t, time.Date(2026, 12, 20, 3, 43, 42, 0, time.UTC), weekly.ResetsAt)
	hours := events[1].(run.Status)
	require.Equal(t, run.StatusUsageLimit, hours.Kind)
	require.Equal(t, "antigravity_5_hour", hours.Window)
	require.InDelta(t, 1.0, hours.Utilization, 1e-9)
}
