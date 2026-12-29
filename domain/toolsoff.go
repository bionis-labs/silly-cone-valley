package domain

import (
	"slices"
	"strings"
)

const (
	useAsk      = "Use " + GatewayToolPrefix + "owner_ask."
	usePropose  = "Use " + GatewayToolPrefix + "owner_propose."
	useProgress = "Use " + GatewayToolPrefix + progressToolName + "."
	scheduling  = "The app schedules work itself."
	worktrees   = "The app gives you your worktree."
)

var sessionToolsOff = []struct{ name, instead string }{
	{"AskUserQuestion", useAsk},
	{"EnterPlanMode", usePropose},
	{"ExitPlanMode", usePropose},
	{"TodoWrite", useProgress},
	{"TaskCreate", useProgress},
	{"TaskGet", useProgress},
	{"TaskList", useProgress},
	{"TaskUpdate", useProgress},
	{"CronCreate", scheduling},
	{"CronDelete", scheduling},
	{"CronList", scheduling},
	{"ScheduleWakeup", scheduling},
	{"RemoteTrigger", scheduling},
	{"EnterWorktree", worktrees},
	{"ExitWorktree", worktrees},
}

func SessionToolsOff() []string {
	names := make([]string, len(sessionToolsOff))
	for i, t := range sessionToolsOff {
		names[i] = t.name
	}
	return names
}

func toolOff(tool string) (instead string, off bool) {
	i := slices.IndexFunc(sessionToolsOff, func(t struct{ name, instead string }) bool { return t.name == tool })
	if i < 0 {
		return "", false
	}
	return sessionToolsOff[i].instead, true
}

func SessionToolsGuidance(gateway []string) string {
	names := SessionToolsOff()
	off := "Claude Code's " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " are off in this app." +
		" There is no plan mode: when you plan before you build, do it in your reply and go on." +
		" The app schedules work itself and gives you your worktree."
	if slices.Contains(gateway, GatewayToolPrefix+"schedule_save") {
		off += " When the owner wants something done again and again, or when a file shows something, make it with " + GatewayToolPrefix + "schedule_save; the watch-and-schedule skill says how. Every schedule repeats. For something that happens once, tell the owner it cannot be scheduled yet."
	}
	if slices.Contains(gateway, GatewayToolPrefix+"project_add") {
		off += " Your chat needs no project: answer general questions here. When the owner wants a new project, or to change what one works in, do it yourself with your shell, " + GatewayToolPrefix + "project_add and " + GatewayToolPrefix + "project_change; the set-up-a-project skill says how."
	}
	if slices.Contains(gateway, GatewayToolPrefix+"app_change") {
		off += " When the owner wants someone hired, sent home or changed, a skill added, or the weather or notifications set, do it yourself with " + GatewayToolPrefix + "app_change; the run-the-app skill says how."
	}
	off += "\n\n" + hiddenBrowserGuidance
	if asks := AskGuidance(gateway); asks != "" {
		return asks + " " + off
	}
	return off
}

const hiddenBrowserGuidance = "For a screenshot or a test in a hidden browser, prefer a headless shell: Playwright's own Chromium in its default headless mode (npx playwright install --only-shell chromium), or Puppeteer with headless: 'shell' (npx puppeteer browsers install chrome-headless-shell)." +
	" On a Mac, Google Chrome and Chrome for Testing make an icon jump in the owner's Dock at every hidden start, and so does Playwright with its channel set to chrome or chromium." +
	" Leave a project's own tests as they are."

const BackgroundGuidance = `Run commands that take time in the background. You cannot read the owner's messages while a command runs in the foreground.

- Set run_in_background on every command that has no end or may take more than 30 seconds: servers, watchers, followed logs, builds, full test suites, installs, downloads, slow scripts and long requests. If you are not sure, use it.
- Then go on with other work. If there is none, say what you are waiting for and end your turn.
- You get a message when the command ends, with how it ended and the path of its log. Read the log before you say what happened.
- Do not wait with sleep and do not check again and again.
- Stop what you no longer need with TaskStop.
- A background command ends when your session ends, and submitting a task ends your session. Have the results you need before you submit.`
