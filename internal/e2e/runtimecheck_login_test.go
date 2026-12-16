package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func awaitLoginPause(t *testing.T, f *floor) {
	t.Helper()
	_, err := f.b.Thread.Send(t.Context(), "erlich", "fake:authfail go")
	require.NoError(t, err)
	eventually.Until(t, func() bool { return f.b.Run.Lane().Reason == run.LaneLogin }, time.Minute, 50*time.Millisecond, "the failed login pauses the lane")
}

func TestRuntimeCheckLogin_APassingCheckAfterNotSignedInClearsTheLoginPauseAndWaitingTasksStart(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}, {key: "b"}})
	setFakeCheck(t, f.cfg.Home, "unsigned")
	awaitLoginPause(t, f)
	eventually.Until(t, func() bool { return f.b.Claude.Latest().State() == domain.RuntimeNotSignedIn }, time.Minute, 50*time.Millisecond, "the failed login made the engine look again")
	f.b.Schedule.Kick()
	eventually.Never(t, func() bool { return f.get(t, "a").State != "ready" || f.get(t, "b").State != "ready" }, 2*time.Second, 100*time.Millisecond, "nothing starts while signed out")

	setFakeCheck(t, f.cfg.Home, "ok")
	require.False(t, f.b.Claude.Check(t.Context()).Blocks())

	require.False(t, f.b.Run.Lane().Paused, "a login the check saw clears the login pause, as I signed in again would")
	f.awaitLive(t, "a")
	f.awaitLive(t, "b")
}

func TestRuntimeCheckLogin_ALoginPauseTheCheckCannotExplainStaysForTheOwnerToConfirm(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}})
	awaitLoginPause(t, f)
	require.Equal(t, domain.RuntimeOK, f.b.Claude.Check(t.Context()).State(), "the CLI says it is signed in, as with an expired token")

	f.b.Schedule.Kick()

	eventually.Never(t, func() bool { return !f.b.Run.Lane().Paused || f.get(t, "a").State != "ready" }, 2*time.Second, 100*time.Millisecond, "only the owner confirms this one")
	f.b.Run.ConfirmLogin()
	f.awaitLive(t, "a")
}

func TestRuntimeCheckLogin_APassingCheckThatWasNeverNotSignedInDoesNotTouchAnOwnerHold(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}})
	setFakeCheck(t, f.cfg.Home, "old")
	require.True(t, f.b.Claude.Check(t.Context()).Blocks())
	f.b.Run.HoldLane()

	setFakeCheck(t, f.cfg.Home, "ok")
	f.b.Claude.Check(t.Context())
	f.b.Schedule.Kick()

	eventually.Never(t, func() bool { return f.get(t, "a").State != "ready" }, 2*time.Second, 100*time.Millisecond)
	require.Equal(t, run.LaneOwner, f.b.Run.Lane().Reason)
}

func usualFolderWorld(t *testing.T, name string, explicit bool) (cfg config.Config, usual string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home := filepath.Join(base, "home")
	usual = filepath.Join(home, ".local", "bin", "claude")
	require.NoError(t, os.MkdirAll(filepath.Dir(usual), 0o755))
	require.NoError(t, os.Symlink(fakeBinary, usual))
	cfg = config.Defaults(filepath.Join(base, "root"), home)
	cfg.Codex.Binary = "/nonexistent/codex"
	cfg.Antigravity.Binary = "/nonexistent/agy"
	cfg.Team = config.TeamFull
	cfg.Claude = config.Claude{Binary: name, Explicit: explicit, Env: []string{"PATH=" + filepath.Join(base, "empty"), "HOME=" + home}}
	return cfg, usual
}

func TestRuntimeCheckLogin_AClaudeFoundInAUsualFolderIsTheOneTheCheckAndTheRunsUse(t *testing.T) {
	t.Parallel()
	cfg, usual := usualFolderWorld(t, "claude", false)
	b, err := bridges.New(t.Context(), cfg, testLogger())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	require.Equal(t, domain.RuntimeOK, b.Claude.Latest().State())
	require.Equal(t, usual, b.Claude.Latest().Binary(), "the card says which program it is")
	started, err := b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err, "the run starts the same program: the bare name is on no path")
	eventually.Until(t, func() bool {
		detail, err := b.Run.Detail(t.Context(), started.RunID, 0, 1)
		return err == nil && detail.Run.State == "live"
	}, time.Minute, 50*time.Millisecond)
}

func TestRuntimeCheckLogin_AnExplicitBinaryIsNeverReplacedByAFolderSearch(t *testing.T) {
	t.Parallel()
	cfg, usual := usualFolderWorld(t, "claude", true)
	b, err := bridges.New(t.Context(), cfg, testLogger())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	require.Equal(t, "claude", b.Claude.Latest().Binary(), "the owner named claude, so the program in ~/.local/bin is not swapped in")
	require.NotEqual(t, usual, b.Claude.Latest().Binary())
}
