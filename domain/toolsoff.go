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
	if KeepsChecklist(gateway) {
		off += " Start a server, a watcher or any other command that keeps running with run_in_background, so the owner's messages still reach you, and stop it with TaskStop when it is no longer needed."
	}
	if asks := AskGuidance(gateway); asks != "" {
		return asks + " " + off
	}
	return off
}
