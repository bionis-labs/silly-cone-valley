package e2e_test

import (
	"bufio"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const toolProbeAgent = `---
name: toolprobe
description: Reports the names of its tools.
tools: Read, AskUserQuestion, EnterPlanMode, ExitPlanMode, TodoWrite, TaskCreate, TaskGet, TaskList, TaskUpdate, CronCreate, CronDelete, CronList, ScheduleWakeup, RemoteTrigger, EnterWorktree, ExitWorktree
---
You report the names of your tools when asked.
`

const toolProbePrompt = `Use the Agent tool exactly once, with subagent_type toolprobe and run_in_background false, and give it this prompt: "Reply with the exact names of every tool you have, comma-separated, nothing else. Do not call any tool." Then reply with the subagent's answer verbatim and nothing else.`

func terminalEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == "CLAUDECODE" || strings.HasPrefix(name, "CLAUDE_CODE_") || strings.HasPrefix(name, "CLAUDE_AGENT_SDK_")
	})
}

func initializeModes(t *testing.T, log string) []string {
	t.Helper()
	f, err := os.Open(log)
	require.NoError(t, err)
	defer f.Close()
	var modes []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for scanner.Scan() {
		var line struct {
			Type     string `json:"type"`
			Response struct {
				Response struct {
					Mode *string `json:"current_permission_mode"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) == nil && line.Type == "control_response" && line.Response.Response.Mode != nil {
			modes = append(modes, *line.Response.Response.Mode)
		}
	}
	return modes
}

func TestRealClaude_ASessionWhoseSettingsStartInPlanModeWorksInDefaultModeAndNoTurnedOffToolReachesASessionOrASubagent(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI, your login and your own ~/.claude")
	realHome, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	log := filepath.Join(base, "claude-stdout.log")
	cfg := setupConfig(t, base, realHome, log).WithLoginEnvironment(terminalEnvironment())
	richard, celeste := filepath.Join(cfg.PersonaDir(), "richard"), filepath.Join(cfg.PersonaDir(), "celeste")
	for _, folder := range []string{richard, celeste} {
		t.Cleanup(func() { removeCliFolders(t, realHome, folder) })
		require.NoError(t, os.MkdirAll(filepath.Join(folder, ".claude", "agents"), 0o700))
	}
	require.NoError(t, os.WriteFile(filepath.Join(richard, ".claude", "agents", "toolprobe.md"), []byte(toolProbeAgent), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(celeste, ".claude", "settings.json"), []byte(`{"permissions":{"defaultMode":"plan"}}`), 0o600))
	b, err := bridges.New(t.Context(), cfg, testLogger(), bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	require.NoError(t, b.Recover(t.Context()))
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = b.Roster.SetOwnSetup(t.Context(), "celeste", true)
	require.NoError(t, err)
	turn := func(runID string, n int) {
		eventually.Until(t, func() bool {
			detail, err := b.Run.Detail(t.Context(), runID, 0, 1)
			require.NoError(t, err)
			for _, card := range detail.Run.Approvals {
				t.Logf("card: %s %s %s", card.Tool, card.Reason, card.Input)
				require.NoError(t, b.Run.Decide(t.Context(), card.ID, run.DecideInput{Decision: "allow"}))
			}
			return detail.Run.Turns >= n && !detail.Run.TurnRunning
		}, 4*time.Minute, time.Second, "no answer; is claude logged in?")
	}
	initOf := func(runID string) domain.RunInitValidated {
		detail, err := b.Run.Detail(t.Context(), runID, 0, 1000)
		require.NoError(t, err)
		var init domain.RunInitValidated
		for _, e := range detail.Events {
			if i, ok := e.Event.(domain.RunInitValidated); ok {
				init = i
			}
		}
		return init
	}
	noToolOff := func(persona string, init domain.RunInitValidated) {
		t.Logf("%s: permission mode %s, %d tools", persona, init.PermissionMode, len(init.Tools))
		require.NotEmpty(t, init.Tools)
		require.True(t, slices.Contains(init.Tools, "Task") || slices.Contains(init.Tools, domain.ToolAgent), "the subagent tool stays: %v", init.Tools)
		for _, off := range domain.SessionToolsOff() {
			require.NotContains(t, init.Tools, off, "%s's init tool list", persona)
		}
	}

	file := filepath.Join(base, "hello.txt")
	first, err := b.Thread.Send(t.Context(), "celeste", "Use the Write tool to write the single word hi into the file "+file+", then reply with the single word done.")
	require.NoError(t, err)
	turn(first.RunID, 1)
	modes := initializeModes(t, log)
	t.Logf("the CLI's initialize answers reported the permission modes %v", modes)
	require.Equal(t, []string{"plan"}, modes, "the owner's settings start Celeste's session in plan mode")
	written, err := os.ReadFile(file)
	require.NoError(t, err, "the session stayed in plan mode and wrote nothing: %q", personaTexts(t, b, first.RunID))
	require.Equal(t, "hi", strings.TrimSpace(string(written)))
	ownInit := initOf(first.RunID)
	require.Equal(t, "default", ownInit.PermissionMode)
	noToolOff("celeste", ownInit)

	plain, err := b.Thread.Send(t.Context(), "richard", "Reply with the single word ready.")
	require.NoError(t, err)
	turn(plain.RunID, 1)
	plainInit := initOf(plain.RunID)
	require.Equal(t, "auto", plainInit.PermissionMode)
	noToolOff("richard", plainInit)

	said, called := len(personaTexts(t, b, plain.RunID)), len((&taskWorld{b: b}).toolEvents(t, plain.RunID))
	_, err = b.Thread.Send(t.Context(), "richard", toolProbePrompt)
	require.NoError(t, err)
	turn(plain.RunID, 2)
	calls := (&taskWorld{b: b}).toolEvents(t, plain.RunID)[called:]
	for _, c := range calls {
		t.Logf("richard's turn called %s (%s): %s", c.Tool, c.Verdict, c.Input)
	}
	require.True(t, slices.ContainsFunc(calls, func(c domain.ToolRequested) bool {
		return (c.Tool == domain.ToolAgent || c.Tool == "Task") && strings.Contains(c.Input, "toolprobe")
	}), "Richard never started the toolprobe subagent")
	answer := personaTexts(t, b, plain.RunID)[said:]
	t.Logf("the subagent whose definition asks for all 15 says it has: %q", answer)
	require.True(t, hasText(answer, "Read"), "the subagent answered: %q", answer)
	for _, off := range domain.SessionToolsOff() {
		require.False(t, hasText(answer, off), "%s reached the subagent: %q", off, answer)
	}
}
