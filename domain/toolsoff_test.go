package domain_test

import (
	"flag"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var updateToolsOff = flag.Bool("update-tools-off", false, "rewrite testdata/tools_off.txt")

func TestSessionToolsOff_TheGoldenListEveryRegularLaunchTurnsOff(t *testing.T) {
	got := strings.Join(domain.SessionToolsOff(), "\n") + "\n"
	if *updateToolsOff {
		require.NoError(t, os.WriteFile("testdata/tools_off.txt", []byte(got), 0o644))
	}
	want, err := os.ReadFile("testdata/tools_off.txt")
	require.NoError(t, err, "run: go test ./domain -run SessionToolsOff -update-tools-off")
	require.Equal(t, string(want), got)
}

func TestSessionToolsOff_NeverTheSubagentToolMonitorOrTaskStop(t *testing.T) {
	off := domain.SessionToolsOff()

	require.Len(t, off, 15)
	for _, kept := range []string{"Task", domain.ToolAgent, "TaskStop", domain.ToolMonitor, domain.ToolBash, "Skill", "ToolSearch"} {
		require.NotContains(t, off, kept, "the init list calls the subagent tool Task, and the owner keeps it, Monitor and TaskStop")
	}
}

func TestDecideRegular_ATurnedOffToolIsDeniedWithAPointerToWhatToUseInstead(t *testing.T) {
	pointers := map[string]string{
		"AskUserQuestion": "This tool is off in this app. Use mcp__scv__owner_ask.",
		"EnterPlanMode":   "This tool is off in this app. Use mcp__scv__owner_propose.",
		"ExitPlanMode":    "This tool is off in this app. Use mcp__scv__owner_propose.",
		"TodoWrite":       "This tool is off in this app. Use mcp__scv__task_progress.",
		"TaskCreate":      "This tool is off in this app. Use mcp__scv__task_progress.",
		"TaskGet":         "This tool is off in this app. Use mcp__scv__task_progress.",
		"TaskList":        "This tool is off in this app. Use mcp__scv__task_progress.",
		"TaskUpdate":      "This tool is off in this app. Use mcp__scv__task_progress.",
		"CronCreate":      "This tool is off in this app. The app schedules work itself.",
		"CronDelete":      "This tool is off in this app. The app schedules work itself.",
		"CronList":        "This tool is off in this app. The app schedules work itself.",
		"ScheduleWakeup":  "This tool is off in this app. The app schedules work itself.",
		"RemoteTrigger":   "This tool is off in this app. The app schedules work itself.",
		"EnterWorktree":   "This tool is off in this app. The app gives you your worktree.",
		"ExitWorktree":    "This tool is off in this app. The app gives you your worktree.",
	}
	require.ElementsMatch(t, domain.SessionToolsOff(), slices.Collect(maps.Keys(pointers)))
	for tool, pointer := range pointers {
		call, err := domain.ParseToolCall(tool, []byte(`{"questions":[{"question":"Which?"}],"plan":"x","name":"y"}`))
		require.NoError(t, err, tool)

		d := domain.DecideRegular(call, nil, regularScope())

		require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: pointer}, d, tool)
	}
	for _, near := range []string{"askuserquestion", "AskUserQuestion ", "Task", "TaskStop", "mcp__scv__owner_ask", "mcp__x__TodoWrite"} {
		call, err := domain.ParseToolCall(near, nil)
		require.NoError(t, err, near)

		require.Equal(t, domain.LeftToRuntime(), domain.DecideRegular(call, nil, regularScope()), "only exact names are off: %q", near)
	}
}

func TestSessionToolsGuidance_NamesTheEngineToolsTheRunHasAndEveryToolThatIsOff(t *testing.T) {
	off := "Claude Code's AskUserQuestion, EnterPlanMode, ExitPlanMode, TodoWrite, TaskCreate, TaskGet, TaskList, TaskUpdate, CronCreate, CronDelete, CronList, ScheduleWakeup, RemoteTrigger, EnterWorktree and ExitWorktree are off in this app." +
		" There is no plan mode: when you plan before you build, do it in your reply and go on." +
		" The app schedules work itself and gives you your worktree." +
		"\n\nFor a screenshot or a test in a hidden browser, prefer a headless shell: Playwright's own Chromium in its default headless mode (npx playwright install --only-shell chromium), or Puppeteer with headless: 'shell' (npx puppeteer browsers install chrome-headless-shell)." +
		" On a Mac, Google Chrome and Chrome for Testing make an icon jump in the owner's Dock at every hidden start, and so does Playwright with its channel set to chrome or chromium." +
		" Leave a project's own tests as they are."
	every := []string{"mcp__scv__owner_ask", "mcp__scv__owner_propose", "mcp__scv__owner_ask_withdraw", "mcp__scv__task_progress", "mcp__scv__work_submit"}

	require.Equal(t, domain.AskGuidance(every)+" "+off, domain.SessionToolsGuidance(every))
	require.Equal(t, domain.AskGuidance(every[:1])+" "+off, domain.SessionToolsGuidance(every[:1]))
	require.Equal(t, off, domain.SessionToolsGuidance(nil), "a regular run with no way to ask is still told the tools are off")
	require.Equal(t, off, domain.SessionToolsGuidance([]string{"mcp__scv__room_say"}))
}

func TestDecideRegular_ARefusedTimerNamesScheduleSaveWhenTheRunHasIt(t *testing.T) {
	call, err := domain.ParseToolCall("CronCreate", []byte(`{}`))
	require.NoError(t, err)
	scope := regularScope()
	scope.Gateway = []string{"mcp__scv__schedule_save"}

	d := domain.DecideRegular(call, nil, scope)

	require.Equal(t, "This tool is off in this app. The app schedules work itself: use mcp__scv__schedule_save.", d.Reason)
}
