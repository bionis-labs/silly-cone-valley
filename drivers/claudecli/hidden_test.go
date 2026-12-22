package claudecli

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var oddNames = []string{"zeta", "alpha", "we\"ird\\ name $(rm -rf ~)", "tab\there", "naïve-é"}

func settingsOf(t *testing.T, args []string) map[string]any {
	t.Helper()
	for i, a := range args {
		if a == "--settings" {
			var out map[string]any
			require.NoError(t, json.Unmarshal([]byte(args[i+1]), &out))
			return out
		}
	}
	return nil
}

func TestSessionArgs_APlainSetupPersonaGetsEveryHiddenNameOffNextToTheHooksSwitch(t *testing.T) {
	spec := run.SessionSpec{ID: "run-1", Session: "sess-1", Model: "opus", Regular: true, HiddenSkills: oddNames}

	args := sessionArgs(spec, "/tmp/scv-prompt-1.md")

	off := map[string]any{}
	for _, name := range oddNames {
		off[name] = "off"
	}
	require.Equal(t, map[string]any{"disableAllHooks": true, "skillOverrides": off}, settingsOf(t, args))
	require.Equal(t, []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio",
		"--system-prompt-snapshot", "off",
		"--model", "opus", "--disallowedTools", toolsOff, "--permission-mode", "auto", "--no-chrome", "--settings", args[19],
		"--append-system-prompt-file", "/tmp/scv-prompt-1.md", "--session-id", "sess-1",
	}, args)
}

func TestSessionArgs_AnOwnSetupPersonaGetsASettingsObjectJustForTheHiddenNames(t *testing.T) {
	spec := run.SessionSpec{ID: "run-1", Session: "sess-1", Model: "opus", Regular: true, OwnSetup: true, HiddenSkills: []string{"grilling"}}

	args := sessionArgs(spec, "")

	require.Equal(t, map[string]any{"skillOverrides": map[string]any{"grilling": "off"}}, settingsOf(t, args))
	require.NotContains(t, args, "--permission-mode")
}

func TestSessionArgs_AResumeGetsTheSameHiddenNames(t *testing.T) {
	spec := run.SessionSpec{ID: "run-1", Session: "sess-1", Model: "opus", Regular: true, OwnSetup: true, Resume: true, HiddenSkills: []string{"grilling"}}

	args := sessionArgs(spec, "")

	require.Equal(t, map[string]any{"skillOverrides": map[string]any{"grilling": "off"}}, settingsOf(t, args))
	require.Equal(t, []string{"--resume", "sess-1"}, args[len(args)-2:])
}

func TestSessionArgs_NothingHiddenAddsNoSkillOverrides(t *testing.T) {
	args := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true}, "")

	require.Nil(t, settingsOf(t, args))
}
