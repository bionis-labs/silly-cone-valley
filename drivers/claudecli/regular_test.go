package claudecli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const toolsOff = "AskUserQuestion,EnterPlanMode,ExitPlanMode,TodoWrite,TaskCreate,TaskGet,TaskList,TaskUpdate,CronCreate,CronDelete,CronList,ScheduleWakeup,RemoteTrigger,EnterWorktree,ExitWorktree"

func TestSessionArgs_AConfinedLaunchIsByteForByteWhatItWasBeforeTheRegularSession(t *testing.T) {
	spec := run.SessionSpec{
		ID: "run-1", Session: "sess-1", Model: "sonnet", Tools: []string{"Read", "Bash"}, MCPConfig: `{"mcpServers":{}}`, Autocompact: 200000,
	}

	require.Equal(t, []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio", "--permission-mode", "default",
		"--setting-sources", "", "--strict-mcp-config", "--disable-slash-commands",
		"--system-prompt-snapshot", "off", "--no-chrome",
		"--model", "sonnet", "--tools", "Read,Bash", "--mcp-config", `{"mcpServers":{}}`, "--autocompact", "200000",
		"--session-id", "sess-1",
	}, sessionArgs(spec, ""))
	spec.Resume = true
	require.Equal(t, []string{"--resume", "sess-1"}, sessionArgs(spec, "")[len(sessionArgs(spec, ""))-2:])
}

func TestSessionArgs_ASpecThatIsNotRegularIsConfinedWhateverElseItCarries(t *testing.T) {
	args := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Tools: []string{"Read"}, AddDirs: []string{"/shared"}}, "")

	for _, flag := range []string{"--setting-sources", "--strict-mcp-config", "--disable-slash-commands", "--tools"} {
		require.Contains(t, args, flag)
	}
	require.NotContains(t, args, "--disallowedTools", "a confined run has only the tools it is given")
}

func TestSessionArgs_ARegularSessionWithTheOwnersSetupLoadsTheOwnersSettingsAndKeepsTheControlChannel(t *testing.T) {
	spec := run.SessionSpec{
		ID: "run-1", Session: "sess-1", Model: "opus", MCPConfig: `{"mcpServers":{"scv":{}}}`, Autocompact: 100000, Regular: true, OwnSetup: true,
		Tools: []string{"Read"},
	}

	require.Equal(t, []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio",
		"--system-prompt-snapshot", "off",
		"--model", "opus", "--disallowedTools", toolsOff, "--no-chrome", "--mcp-config", `{"mcpServers":{"scv":{}}}`, "--autocompact", "100000", "--session-id", "sess-1",
	}, sessionArgs(spec, ""))
	for _, flag := range []string{"--setting-sources", "--strict-mcp-config", "--disable-slash-commands", "--tools", "--settings", "--agents", "--add-dir", "--permission-mode"} {
		require.NotContains(t, sessionArgs(spec, ""), flag)
	}
	spec.Resume = true
	require.Equal(t, []string{"--resume", "sess-1"}, sessionArgs(spec, "")[len(sessionArgs(spec, ""))-2:])
	require.Equal(t, []string{"--model", "opus", "--disallowedTools", toolsOff}, sessionArgs(spec, "")[11:15], "a resume turns the same tools off")
}

func TestSessionArgs_ARegularSessionWithoutTheOwnersSetupRunsInAutoModeWithTheOwnersHooksOffAndKeepsTheOwnersSettings(t *testing.T) {
	spec := run.SessionSpec{ID: "run-1", Session: "sess-1", Model: "opus", Regular: true}

	require.Equal(t, []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--include-partial-messages", "--permission-prompt-tool", "stdio",
		"--system-prompt-snapshot", "off",
		"--model", "opus", "--disallowedTools", toolsOff, "--permission-mode", "auto", "--no-chrome", "--settings", `{"disableAllHooks":true}`,
		"--append-system-prompt-file", "/tmp/scv-prompt-1.md", "--session-id", "sess-1",
	}, sessionArgs(spec, "/tmp/scv-prompt-1.md"))
	spec.Resume = true
	resumed := sessionArgs(spec, "/tmp/scv-prompt-1.md")
	require.Equal(t, []string{"--append-system-prompt-file", "/tmp/scv-prompt-1.md", "--resume", "sess-1"}, resumed[len(resumed)-4:], "a resumed process is given the prompt again")
	require.Equal(t, []string{"--model", "opus", "--disallowedTools", toolsOff}, resumed[11:15], "a resume turns the same tools off")
}

func TestWritePrompt_WritesTheTextToAFileOnlyTheOwnerReadsAndNothingForNoText(t *testing.T) {
	none, err := writePrompt("")
	require.NoError(t, err)
	require.Empty(t, none)

	path, err := writePrompt("You are Gilfoyle.")
	require.NoError(t, err)
	t.Cleanup(func() { removePrompt(path) })
	text, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "You are Gilfoyle.", string(text))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	removePrompt(path)
	require.NoFileExists(t, path)
}

func TestSessionArgs_ARegularSessionPassesAnAddDirPerFolderAndTheAgentsItWasGiven(t *testing.T) {
	spec := run.SessionSpec{
		ID: "run-1", Model: "opus", Regular: true, OwnSetup: true, AddDirs: []string{"/repo/.scv/shared", "/skills/run-1/.claude/skills"},
		Agents: []run.AgentSpec{{Name: "fresh-reviewer", Description: "d", Prompt: "p", Tools: []string{"Read"}}},
	}

	args := sessionArgs(spec, "")

	tail := args[len(args)-13:]
	require.Equal(t, []string{"--model", "opus", "--disallowedTools", toolsOff, "--no-chrome", "--add-dir", "/repo/.scv/shared", "--add-dir", "/skills/run-1/.claude/skills", "--agents"}, tail[:10])
	require.JSONEq(t, agentsJSON(spec.Agents), tail[10])
	require.Equal(t, []string{"--session-id", "run-1"}, tail[11:])
	require.NotContains(t, args, "--permission-mode")
}

func TestSessionArgs_ARegularSessionWithNoGatewayOrWindowAddsNeitherFlag(t *testing.T) {
	args := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true}, "")

	require.NotContains(t, args, "--mcp-config")
	require.NotContains(t, args, "--autocompact")
	require.Equal(t, []string{"--model", "opus", "--disallowedTools", toolsOff, "--no-chrome", "--session-id", "run-1"}, args[len(args)-7:])
}

func TestTurnArgs_EveryTurnLaunchSaysChromeExactlyOneWayAndOnlyARegularSessionMayHaveIt(t *testing.T) {
	regular := run.SessionSpec{ID: "run-1", Model: "opus", Regular: true}
	ownSetup := run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true}
	withChrome := func(spec run.SessionSpec) run.SessionSpec {
		spec.Chrome = true
		return spec
	}
	confined := run.SessionSpec{ID: "run-1", Model: "opus"}
	for name, launch := range map[string]struct {
		args []string
		flag string
	}{
		"regular with Chrome":            {sessionArgs(withChrome(regular), ""), "--chrome"},
		"regular without":                {sessionArgs(regular, ""), "--no-chrome"},
		"own setup with Chrome":          {sessionArgs(withChrome(ownSetup), ""), "--chrome"},
		"own setup without":              {sessionArgs(ownSetup, ""), "--no-chrome"},
		"confined":                       {sessionArgs(confined, ""), "--no-chrome"},
		"confined that asks for Chrome":  {sessionArgs(withChrome(confined), ""), "--no-chrome"},
		"compaction":                     {compactArgs(run.CompactSpec{Session: "s", Model: "haiku"}), "--no-chrome"},
		"the check that a model answers": {modelCheckArgs("haiku"), "--no-chrome"},
	} {
		said := slices.DeleteFunc(slices.Clone(launch.args), func(arg string) bool { return arg != "--chrome" && arg != "--no-chrome" })

		require.Equal(t, []string{launch.flag}, said, name)
	}
}

func TestCompactArgs_StayConfinedBecauseACompactSpecCannotBeRegular(t *testing.T) {
	args := compactArgs(run.CompactSpec{Session: "s", Model: "haiku"})

	for _, flag := range []string{"--setting-sources", "--strict-mcp-config", "--tools"} {
		require.Contains(t, args, flag)
	}
}

func TestEnvironment_ARegularSessionGetsTheOwnersLoginEnvironmentAndNoneOfTheConfinedOnesAdditions(t *testing.T) {
	r := New(Options{Env: []string{"HOME=/h", "PATH=/p"}, Login: []string{"HOME=/h", "PATH=/p:/more", "CLAUDE_CONFIG_DIR=/cfg", "FIGMA_API_KEY=k", "MY_TOKEN=t"}})
	regular := run.SessionSpec{Regular: true, OwnSetup: true, Env: []string{"SCV_GATEWAY_TOKEN=g"}}
	confined := run.SessionSpec{Env: []string{"SCV_GATEWAY_TOKEN=g", "TMPDIR=/sandbox/tmp"}}

	got := r.sessionEnvironment(regular)

	require.Equal(t, []string{"HOME=/h", "PATH=/p:/more", "CLAUDE_CONFIG_DIR=/cfg", "FIGMA_API_KEY=k", "MY_TOKEN=t", "SCV_GATEWAY_TOKEN=g"}, got)
	regular.OwnSetup = false
	require.Equal(t, append(got, "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1"), r.sessionEnvironment(regular), "last, so they win over the owner's own value")
	for _, fixed := range fixedEnv {
		require.NotContains(t, got, fixed)
	}
	confinedEnv := r.sessionEnvironment(confined)
	require.Equal(t, r.environment(confined.Env), confinedEnv)
	require.Subset(t, confinedEnv, fixedEnv)
	require.NotContains(t, confinedEnv, "CLAUDE_CONFIG_DIR=/cfg")
}

func TestEnvironment_ARegularSessionFallsBackToTheAllowlistWhenNoLoginEnvironmentIsConfigured(t *testing.T) {
	r := New(Options{Env: []string{"HOME=/h", "PATH=/p"}})

	require.Equal(t, []string{"HOME=/h", "PATH=/p", "X=1"}, r.sessionEnvironment(run.SessionSpec{Regular: true, OwnSetup: true, Env: []string{"X=1"}}))
}

func realDirs(t *testing.T) (workspaces, personas, worktree string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	workspaces, personas, worktree = filepath.Join(base, "ws"), filepath.Join(base, "persona"), filepath.Join(base, "repo", ".scv", "worktrees", "task-1")
	for _, dir := range []string{filepath.Join(workspaces, "run-1"), filepath.Join(personas, "celeste"), worktree} {
		require.NoError(t, os.MkdirAll(dir, 0o700))
	}
	return workspaces, personas, worktree
}

func TestValidate_ARegularSessionRunsInAPersonaFolderOrAnEngineWorktreeAndAConfinedOneOnlyInsideTheWorkspaces(t *testing.T) {
	workspaces, personas, worktree := realDirs(t)
	r := New(Options{Binary: "claude", WorkspaceRoot: workspaces, PersonaRoot: personas})
	regular := func(dir string) run.SessionSpec {
		return run.SessionSpec{ID: "r", Controller: stubController{}, Dir: dir, Regular: true}
	}
	confined := func(dir string) run.SessionSpec {
		return run.SessionSpec{ID: "r", Controller: stubController{}, Dir: dir}
	}

	require.NoError(t, r.validate(regular(filepath.Join(personas, "celeste"))))
	require.NoError(t, r.validate(regular(worktree)))
	require.Error(t, r.validate(regular(filepath.Join(workspaces, "run-1"))))
	require.Error(t, r.validate(regular(personas)))
	require.Error(t, r.validate(regular(filepath.Dir(personas))))
	require.Error(t, r.validate(regular(filepath.Dir(worktree))))
	require.Error(t, r.validate(regular(filepath.Join(worktree, "src"))))
	require.NoError(t, r.validate(confined(filepath.Join(workspaces, "run-1"))))
	require.Error(t, r.validate(confined(filepath.Join(personas, "celeste"))))
	require.Error(t, r.validate(confined(worktree)))
	require.Error(t, New(Options{Binary: "claude", WorkspaceRoot: workspaces}).validate(regular(filepath.Join(personas, "celeste"))))
}

func TestSweep_AcceptsAPersonaFolderOrAnEngineWorktreeAndSweepsNothingElse(t *testing.T) {
	workspaces, personas, worktree := realDirs(t)
	r := New(Options{WorkspaceRoot: workspaces, PersonaRoot: personas})

	_, err := r.Sweep(t.Context(), filepath.Join(personas, "celeste"), "")
	require.NoError(t, err)
	_, err = r.Sweep(t.Context(), filepath.Join(workspaces, "run-1"), "")
	require.NoError(t, err)
	_, err = r.Sweep(t.Context(), worktree, "")
	require.NoError(t, err)
	for _, outside := range []string{filepath.Dir(workspaces), filepath.Dir(worktree)} {
		swept, err := r.Sweep(t.Context(), outside, "")
		require.NoError(t, err)
		require.Zero(t, swept, "a folder that is not the app's own is never swept")
	}
	swept, err := New(Options{WorkspaceRoot: workspaces}).Sweep(t.Context(), filepath.Join(personas, "celeste"), "")
	require.NoError(t, err)
	require.Zero(t, swept)
}

func TestOnlyForSession_ARegularSessionInAPersonaFolderOrAWorktreeKillsOnlyEngineLaunchedProcesses(t *testing.T) {
	workspaces, personas, worktree := realDirs(t)

	require.NotNil(t, onlyForSession(run.SessionSpec{Regular: true, Dir: filepath.Join(personas, "celeste")}))
	require.NotNil(t, onlyForSession(run.SessionSpec{Regular: true, Dir: worktree}))
	require.NotNil(t, onlyForSession(run.SessionSpec{Dir: worktree}))
	require.Nil(t, onlyForSession(run.SessionSpec{Dir: filepath.Join(workspaces, "run-1")}))
}

func TestDecisionAnswer_ADeferredDecisionGivesNoOpinionAndNothingEverAnswersAllowForIt(t *testing.T) {
	require.Equal(t, map[string]any{}, decisionAnswer(run.Decision{Verdict: run.VerdictLeftToRuntime, Reason: "left to Claude"}, nil))
	for _, d := range []run.Decision{{Verdict: run.VerdictLeftToRuntime}, {Verdict: run.VerdictDeny, Reason: "no"}, {Verdict: "made_up"}} {
		answer, ok := decisionAnswer(d, nil).(map[string]any)
		require.True(t, ok)
		if out, present := answer["hookSpecificOutput"].(map[string]any); present {
			require.NotEqual(t, "allow", out["permissionDecision"], d)
		}
	}
	out := decisionAnswer(run.Decision{Verdict: run.VerdictDeny, Reason: "no"}, nil).(map[string]any)["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "deny", out["permissionDecision"])
	require.Equal(t, "no", out["permissionDecisionReason"])
	out = decisionAnswer(run.Decision{Verdict: run.VerdictAllow}, nil).(map[string]any)["hookSpecificOutput"].(map[string]any)
	require.Equal(t, "allow", out["permissionDecision"])
}

func TestValidateInit_ARegularSessionMayHaveTheOwnersToolsServersAndPermissionMode(t *testing.T) {
	s := &session{spec: run.SessionSpec{Regular: true, MCPConfig: "{}"}, events: make(chan run.Event, 4), abandon: make(chan struct{})}

	s.validateInit(run.SessionStarted{PermissionMode: "acceptEdits", Tools: []string{"Bash", "Read", "Edit", "Skill", "mcp__scv__memory_save", "mcp__figma__get_file"}})

	require.Empty(t, s.events)
}

func TestSetupNote_APlainRunThatDidNotStartInAutoModeCarriesASentenceAndNothingElseDoes(t *testing.T) {
	cases := map[string]struct {
		spec run.SessionSpec
		mode string
		note string
	}{
		"plain, auto":         {run.SessionSpec{Regular: true}, "auto", ""},
		"plain, default":      {run.SessionSpec{Regular: true}, "default", `Claude Code started this run in the "default" permission mode instead of auto mode, so it may ask you before it uses a tool.`},
		"own setup, default":  {run.SessionSpec{Regular: true, OwnSetup: true}, "default", ""},
		"confined, default":   {run.SessionSpec{}, "default", ""},
		"plain, bypass, etc.": {run.SessionSpec{Regular: true}, "bypassPermissions", `Claude Code started this run in the "bypassPermissions" permission mode instead of auto mode, so it may ask you before it uses a tool.`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := &session{spec: c.spec}

			got := s.withSetupNote(run.SessionStarted{PermissionMode: c.mode})

			require.Equal(t, run.SessionStarted{PermissionMode: c.mode, Note: c.note}, got)
		})
	}
	require.Equal(t, run.Message{Text: "hi"}, (&session{spec: run.SessionSpec{Regular: true}}).withSetupNote(run.Message{Text: "hi"}))
}

type stubController struct{}

func (stubController) Decide(context.Context, run.ToolRequest) (run.Decision, error) {
	return run.Decision{}, nil
}

func (stubController) Approve(context.Context, run.ToolRequest) (run.Approval, error) {
	return run.Approval{}, nil
}
