package claudecli

import (
	"slices"
	"strings"
)

const nonessentialTrafficOff = "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"

var fixedEnv = []string{
	"TERM=dumb",
	"DISABLE_AUTOUPDATER=1",
	"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
	nonessentialTrafficOff,
	"ENABLE_TOOL_SEARCH=false",
	"MCP_TIMEOUT=10000",
	"CLAUDE_CODE_MCP_AUTO_BACKGROUND_MS=0",
	"CLAUDE_CODE_MAX_SUBAGENT_SPAWN_DEPTH=1",
	"CLAUDE_CODE_MAX_CONCURRENT_SUBAGENTS=2",
}

var (
	droppedPrefixes = []string{"ANTHROPIC_", "GPG_", "AWS_", "GOOGLE_", "AZURE_", "CLAUDE_CODE_", "CLAUDE_AGENT_SDK_"}
	droppedExact    = []string{"CLAUDE_CODE_OAUTH_TOKEN", "CLAUDECODE", "CLAUDE_PID", "SSH_AUTH_SOCK", "GITHUB_TOKEN"}
	droppedSuffixes = []string{"_TOKEN", "_KEY", "_SECRET", "_PASSWORD"}
)

func dropped(name string) bool {
	return slices.Contains(droppedExact, name) ||
		slices.ContainsFunc(droppedPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) ||
		slices.ContainsFunc(droppedSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

func buildEnv(base, extra []string) []string {
	env := make([]string, 0, len(base)+len(extra)+len(fixedEnv))
	for _, entry := range base {
		name, _, ok := strings.Cut(entry, "=")
		if ok && !dropped(name) {
			env = append(env, entry)
		}
	}
	env = append(env, extra...)
	return append(env, fixedEnv...)
}
