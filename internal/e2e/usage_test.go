package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestUsageWalk_ALimitPausesTheLaneAndTheResetBringsTheCutOffRunBackWithoutHelp(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := config.Defaults(filepath.Join(base, "root"), filepath.Join(base, "home"))
	cfg.Codex.Binary = "/nonexistent/codex"
	cfg.Antigravity.Binary = "/nonexistent/agy"
	cfg.Team = config.TeamFull
	cfg.Claude = config.Claude{Binary: fakeBinary, Env: []string{"PATH=" + os.Getenv("PATH")}}
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithResumeJitter(func() time.Duration { return 0 }))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	started, err := b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	turns := func() int {
		detail, err := b.Run.Detail(t.Context(), started.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns
	}
	eventually.Until(t, func() bool { return turns() >= 1 }, 30*time.Second, 20*time.Millisecond)

	require.NoError(t, b.Run.Send(t.Context(), started.RunID, "fake:usagelimitsoon"))

	eventually.Until(t, func() bool { return b.Run.Lane().Paused }, 30*time.Second, 20*time.Millisecond)
	require.Equal(t, run.LaneUsage, b.Run.Lane().Reason)
	require.ErrorIs(t, b.Run.CanStart("jared"), run.ErrLanePaused)
	usage, err := b.Run.Usage(t.Context(), time.Time{})
	require.NoError(t, err)
	require.True(t, usage.Chip)
	require.Equal(t, 1, usage.Limits)
	before := turns()

	eventually.Until(t, func() bool { return !b.Run.Lane().Paused }, 30*time.Second, 50*time.Millisecond, "the lane reopens at the reset")
	eventually.Until(t, func() bool { return turns() > before }, 30*time.Second, 50*time.Millisecond, "the cut-off run is told to carry on and answers")

	diagnostics, err := os.ReadFile(filepath.Join(cfg.LogsDir(), "limits.jsonl"))
	require.NoError(t, err)
	require.Contains(t, string(diagnostics), "usage_limit")
}
