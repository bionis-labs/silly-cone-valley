package domain

import (
	"path/filepath"
	"slices"
	"strings"
)

const (
	engineWriteSentence   = "This is the app's own data. Runs never write it."
	KnowledgeCopySentence = "These are copies. Change an entry with " + GatewayToolPrefix + KnowledgeSaveTool + "."
)

const (
	ToolNotebookEdit = "NotebookEdit"
	ToolMultiEdit    = "MultiEdit"
	ToolMonitor      = "Monitor"
	ToolWorkflow     = "Workflow"
)

func JudgedInRegular(tool string) bool {
	_, writes := pathFields[tool]
	_, off := toolOff(tool)
	return writes || off
}

func DecideRegular(call ToolCall, resolved []ResolvedPath, scope Scope) PolicyDecision {
	if instead, off := toolOff(call.tool); off {
		if instead == scheduling && slices.Contains(scope.Gateway, GatewayToolPrefix+"schedule_save") {
			instead = "The app schedules work itself: use " + GatewayToolPrefix + "schedule_save."
		}
		return PolicyDecision{Verdict: VerdictDeny, Tier: TierT4, Reason: "This tool is off in this app. " + instead}
	}
	switch {
	case !JudgedInRegular(call.tool):
		return LeftToRuntime()
	case len(resolved) != len(call.paths):
		return PolicyDecision{Verdict: VerdictDeny, Tier: TierT4, Reason: "the paths of the call were not resolved"}
	}
	for _, p := range resolved {
		named := []string{p.Requested, p.Resolved}
		switch {
		case slices.ContainsFunc(named, inodePlace):
			return PolicyDecision{Verdict: VerdictDeny, Tier: TierT4, Reason: "a path that names a file by number and not by place: " + p.Requested}
		case slices.ContainsFunc(named, func(path string) bool { return enginePlace(withoutDataVolume(path), scope) }):
			reason := engineWriteSentence
			if slices.ContainsFunc(named, func(path string) bool { return knowledgeCopy(withoutDataVolume(path), scope) }) {
				reason = KnowledgeCopySentence
			}
			return PolicyDecision{Verdict: VerdictDeny, Tier: TierT4, Reason: reason}
		}
	}
	return LeftToRuntime()
}

func knowledgeCopy(path string, scope Scope) bool {
	rest, ok := foldCut(scope.EngineRoot, path)
	parts := strings.Split(strings.Trim(filepath.ToSlash(rest), "/"), "/")
	return ok && len(parts) > 4 && foldKey(parts[0]) == foldKey("skills") && foldKey(parts[1]) == foldKey("runs") && foldKey(parts[3]) == foldKey(KnowledgeCopiesFolder)
}

func LeftToRuntime() PolicyDecision {
	return PolicyDecision{Verdict: VerdictLeftToRuntime, Tier: TierT0, Reason: "left to the permission rules of the regular Claude session"}
}

func RegularAsk(tool string) PolicyDecision {
	return PolicyDecision{Verdict: VerdictAsk, Tier: TierT2, Cause: CauseRuntimeAsk, Reason: "the owner's Claude settings ask before " + tool}
}

const (
	SlashClear  = "/clear"
	SlashResume = "/resume"
)

func SlashCommandOf(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	first, _, _ = strings.Cut(first, "\n")
	first, _, _ = strings.Cut(first, "\t")
	return strings.ToLower(first)
}

func CheckRegularMessage(text string) error {
	switch SlashCommandOf(text) {
	case SlashClear:
		return invalid("text", "/clear would move Claude to a conversation the app does not know about. Use New conversation, or send /clear in the persona's own conversation")
	case SlashResume:
		return invalid("text", "/resume is not available here: it would move Claude to a conversation the app does not know about. Use New conversation to start over")
	}
	return nil
}
