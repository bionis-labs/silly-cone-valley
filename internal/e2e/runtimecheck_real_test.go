package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
)

func TestRealRuntimeCheck_TheInstalledCLIPassesTheCheckWithoutAnyModelCall(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to check the real claude CLI and your login")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + realHome, "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	installed, err := exec.Command("claude", "--version").Output()
	require.NoError(t, err)

	located := claudecli.Locate("claude", false, env, realHome)
	require.True(t, filepath.IsAbs(located), "found on the path or in a usual folder: %s", located)
	probe := claudecli.New(claudecli.Options{Binary: located, Env: env}).Inspect(t.Context())

	require.Equal(t, located, probe.Binary)
	require.Equal(t, strings.TrimSpace(string(installed)), strings.TrimSpace(probe.VersionOutput))
	require.Equal(t, domain.SignedIn, probe.SignIn)
	check := domain.JudgeRuntime(probe)
	require.False(t, check.Blocks(), "state %s, found %s", check.State(), check.Found())
	require.Contains(t, []domain.RuntimeState{domain.RuntimeOK, domain.RuntimeNewerMinor}, check.State())
}

func TestRealRuntimeCheck_AConfigFolderWithoutCredentialsIsNotSignedInAndNoRunStarts(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to check the real claude CLI with a scratch config folder")
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	scratchHome := filepath.Join(base, "home")
	scratchConfig := filepath.Join(base, "claude-config")
	require.NoError(t, os.MkdirAll(scratchHome, 0o700))
	require.NoError(t, os.MkdirAll(scratchConfig, 0o700))
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + scratchHome, "CLAUDE_CONFIG_DIR=" + scratchConfig}

	probe := claudecli.New(claudecli.Options{Binary: "claude", Env: env}).Inspect(t.Context())

	require.Equal(t, domain.SignedOut, probe.SignIn)
	check := domain.JudgeRuntime(probe)
	require.Equal(t, domain.RuntimeNotSignedIn, check.State())
	require.True(t, check.Blocks())

	e := startEngineWith(t, filepath.Join(base, "root"), scratchHome, []string{"CLAUDE_CONFIG_DIR=" + scratchConfig})
	require.Equal(t, "not_signed_in", e.claude().State)
	e.queuedFor("erlich")
	require.Empty(t, e.allRuns())
}
