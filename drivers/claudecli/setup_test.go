package claudecli_test

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func regularFake(t *testing.T, scenario string, ownSetup bool, prompt string) (run.Session, run.SessionSpec) {
	t.Helper()
	personas, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	dir := filepath.Join(personas, "gilfoyle")
	require.NoError(t, os.Mkdir(dir, 0o700))
	spec := fakeSpec(t, newController())
	spec.Dir, spec.Regular, spec.OwnSetup, spec.Prompt = dir, true, ownSetup, prompt
	rt := fakeRuntime(scenario, func(o *claudecli.Options) { o.PersonaRoot = personas })
	return startFakeSpec(t, rt, spec), spec
}

func TestStart_APersonaWithoutTheOwnersSetupRunsInAutoModeWithTheOwnersHooksAndCLAUDEmdsOffAndItsPromptInAFileThatGoesWithTheProcess(t *testing.T) {
	t.Parallel()
	s, _ := regularFake(t, "args", false, "You are Gilfoyle.")
	require.NoError(t, s.Send(t.Context(), "go"))

	var args []string
	require.NoError(t, json.Unmarshal([]byte(texts(drain(t, s, turnDone))), &args))

	require.Equal(t, "auto", args[slices.Index(args, "--permission-mode")+1])
	require.Equal(t, `{"disableAllHooks":true}`, args[slices.Index(args, "--settings")+1])
	require.NotContains(t, args, "--setting-sources", "the owner's settings, skills, plugins and permission rules still load")
	at := slices.Index(args, "--append-system-prompt-file")
	require.GreaterOrEqual(t, at, 0)
	file := args[at+1]
	text, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "You are Gilfoyle.", string(text))
	info, err := os.Stat(file)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	_, err = s.Stop(context.Background(), time.Second)
	require.NoError(t, err)
	require.NoFileExists(t, file)
}

func TestStart_APersonaWithTheOwnersSetupKeepsTheOwnersModeAndHooksAndStillGetsItsPrompt(t *testing.T) {
	t.Parallel()
	s, _ := regularFake(t, "args", true, "You are Gilfoyle.")
	require.NoError(t, s.Send(t.Context(), "go"))

	var args []string
	require.NoError(t, json.Unmarshal([]byte(texts(drain(t, s, turnDone))), &args))

	require.NotContains(t, args, "--permission-mode")
	require.NotContains(t, args, "--settings")
	require.Contains(t, args, "--append-system-prompt-file")
}

func TestStart_ThePlainSetupTurnsOffTheOwnersCLAUDEmdsAndAutoMemoryInTheEnvironmentAndTheOwnersSetupDoesNot(t *testing.T) {
	t.Parallel()
	for ownSetup, want := range map[bool]string{false: "1", true: ""} {
		s, _ := regularFake(t, "env", ownSetup, "")
		require.NoError(t, s.Send(t.Context(), "go"))

		var env map[string]string
		require.NoError(t, json.Unmarshal([]byte(texts(drain(t, s, turnDone))), &env))

		require.Equal(t, want, env["CLAUDE_CODE_DISABLE_CLAUDE_MDS"], ownSetup)
		require.Equal(t, want, env["CLAUDE_CODE_DISABLE_AUTO_MEMORY"], ownSetup)
	}
}

func TestStart_ARunWithNoPromptPassesNoPromptFile(t *testing.T) {
	t.Parallel()
	s, _ := regularFake(t, "args", false, "")
	require.NoError(t, s.Send(t.Context(), "go"))

	var args []string
	require.NoError(t, json.Unmarshal([]byte(texts(drain(t, s, turnDone))), &args))

	require.NotContains(t, args, "--append-system-prompt-file")
}
