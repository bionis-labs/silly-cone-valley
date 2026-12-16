package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	personaFolder = engineRoot + "/persona/celeste"
	writeReason   = "This is the app's own data. Runs never write it."
)

func regularScope() domain.Scope { return engineScope(personaFolder) }

func TestDecideRegular_AWriteByAFileToolToTheEngineFolderIsDeniedInEverySpelling(t *testing.T) {
	for _, tt := range engineFolderSpellings {
		for _, tool := range engineWriteTools {
			d := tt.decide(t, tool, engineScope(engineClone))

			require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: writeReason}, d, tt.name+" "+tool)
		}
	}
}

func TestDecideRegular_AReadOrASearchOfTheEngineFolderIsLeftToRuntimeInEverySpelling(t *testing.T) {
	for _, tt := range engineFolderSpellings {
		for _, tool := range engineReadTools {
			d := tt.decide(t, tool, engineScope(engineClone))

			require.Equal(t, domain.LeftToRuntime(), d, tt.name+" "+tool)
		}
	}
}

func TestDecideRegular_OnlyTheFileToolsThatWriteAndTheSteeredToolsAreJudged(t *testing.T) {
	for _, tool := range append(domain.SessionToolsOff(), engineWriteTools...) {
		require.True(t, domain.JudgedInRegular(tool), tool)
	}
	for _, tool := range []string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob, domain.ToolBash, domain.ToolMonitor, domain.ToolWorkflow, "NotebookRead", "LSP", "Artifact", "TaskStop", "Task", domain.ToolAgent, "WebSearch", "WebFetch", "mcp__x__y", "Skill"} {
		require.False(t, domain.JudgedInRegular(tool), tool)
	}
}

func TestDecideRegular_ThePersonasOwnFolderUnderTheEngineFolderIsLeftToRuntime(t *testing.T) {
	for _, read := range []engineRead{
		{raw: personaFolder + "/notes.md"},
		{raw: "notes.md"},
		{raw: personaFolder},
		{raw: "docs/ref.txt", resolved: personaFolder + "/docs/real.txt"},
	} {
		for _, tool := range []string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob, domain.ToolEdit, domain.ToolWrite} {
			d := read.decide(t, tool, regularScope())

			require.Equal(t, domain.VerdictLeftToRuntime, d.Verdict, read.raw+" "+tool)
		}
	}
}

func TestDecideRegular_AnotherPersonasFolderAndASkillCopyCanBeReadButNotWritten(t *testing.T) {
	for _, path := range []string{engineRoot + "/persona/other/notes.md", engineRoot + "/skills/runs/run-1/.claude/skills/small-changes/SKILL.md"} {
		read := engineRead{raw: path}.decide(t, domain.ToolRead, regularScope())
		require.Equal(t, domain.VerdictLeftToRuntime, read.Verdict, path)
		for _, tool := range engineWriteTools {
			d := engineRead{raw: path}.decide(t, tool, regularScope())

			require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: writeReason}, d, tool+" "+path)
		}
	}
}

func TestDecideRegular_TheClaudeHomeAndCredentialsAreNotDeniedByTheEngine(t *testing.T) {
	for _, path := range []string{
		"/Users/me/.claude/settings.json", "/Users/me/.claude.json", "/Users/me/.claude/CLAUDE.md", "/Users/me/.ssh/id_rsa", "/Users/me/.aws/credentials",
		"/Users/me/.zshrc", "/Users/me/Library/Keychains/login.keychain-db", "/etc/hosts", "/Users/me/dev/other/.env", "/private/tmp/claude-501/-Users-me/s/n.md",
	} {
		for _, tool := range []string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob, domain.ToolEdit, domain.ToolWrite} {
			d := engineRead{raw: path}.decide(t, tool, regularScope())

			require.Equal(t, domain.VerdictLeftToRuntime, d.Verdict, path+" "+tool)
		}
	}
}

func TestDecideRegular_AWriteToAPathThatNamesAFileByNumberIsDeniedAndAReadIsLeftToRuntime(t *testing.T) {
	for _, path := range []string{"/.vol/16777234/12345", dataVolume + "/.vol/1/2"} {
		for _, tool := range engineWriteTools {
			d := engineRead{raw: path}.decide(t, tool, regularScope())

			require.Equal(t, domain.VerdictDeny, d.Verdict, tool+" "+path)
			require.Equal(t, domain.TierT4, d.Tier)
		}
		require.Equal(t, domain.VerdictLeftToRuntime, engineRead{raw: path}.decide(t, domain.ToolRead, regularScope()).Verdict, path)
	}
}

func TestDecideRegular_AWriteWhosePathsWereNotResolvedIsDenied(t *testing.T) {
	call, err := domain.ParseToolCall(domain.ToolWrite, []byte(`{"file_path":"x","content":"y"}`))
	require.NoError(t, err)

	d := domain.DecideRegular(call, nil, regularScope())

	require.Equal(t, domain.VerdictDeny, d.Verdict)
}

func TestDecideRegular_WithNoEngineFolderKnownAWriteIsLeftToRuntime(t *testing.T) {
	scope := domain.Scope{Workspace: engineClone}

	d := engineRead{raw: engineRoot + "/engine/scv.db"}.decide(t, domain.ToolWrite, scope)

	require.Equal(t, domain.VerdictLeftToRuntime, d.Verdict)
}

func TestDecideRegular_NoOtherToolIsJudgedAndNothingEverAllows(t *testing.T) {
	for _, tt := range []struct{ tool, input string }{
		{domain.ToolBash, `{"command":"git push origin main"}`},
		{domain.ToolBash, `{"command":"pwd","dangerouslyDisableSandbox":true}`},
		{domain.ToolBash, `{"command":"cat ` + engineRoot + `/run/ui-token"}`},
		{domain.ToolBash, `{"command":"sqlite3 ` + engineRoot + `/engine/scv.db .tables"}`},
		{domain.ToolRead, `{"file_path":"` + engineRoot + `/run/ui-token"}`},
		{domain.ToolAgent, `{"subagent_type":"general-purpose"}`},
		{"WebFetch", `{"url":"https://example.com"}`},
		{"WebSearch", `{"query":"x"}`},
		{"mcp__other__anything", `{}`},
		{domain.GatewayToolPrefix + "memory_save", `{}`},
	} {
		call, err := domain.ParseToolCall(tt.tool, []byte(tt.input))
		require.NoError(t, err, tt.tool)

		d := domain.DecideRegular(call, nil, regularScope())

		require.Equal(t, domain.VerdictLeftToRuntime, d.Verdict, tt.tool+" "+tt.input)
		require.NotEqual(t, domain.VerdictAllow, d.Verdict)
	}
}

func TestRegularAsk_IsTheOwnersClaudeSettingsAsking(t *testing.T) {
	d := domain.RegularAsk(domain.ToolBash)

	require.Equal(t, domain.VerdictAsk, d.Verdict)
	require.Equal(t, domain.TierT2, d.Tier)
	require.Equal(t, domain.CauseRuntimeAsk, d.Cause)
	_, err := domain.ParseApprovalCause("runtime_ask")
	require.NoError(t, err)
}

func TestDecideRegular_AWriteToAKnowledgeCopyIsDeniedWithAPointerToTheTool(t *testing.T) {
	copyPath := engineRoot + "/skills/runs/11111111-1111-4111-8111-111111111111/knowledge/roots/api/port.md"
	for _, tool := range engineWriteTools {
		for _, raw := range []string{copyPath, "/System/Volumes/Data" + copyPath, engineRoot + "/Skills/RUNS/x/Knowledge/global/a.md"} {
			d := engineRead{raw: raw}.decide(t, tool, regularScope())

			require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: "These are copies. Change an entry with mcp__scv__knowledge_save."}, d, raw+" "+tool)
		}
	}
	d := engineRead{raw: engineRoot + "/skills/runs/x/.claude/skills/a/SKILL.md"}.decide(t, domain.ToolWrite, regularScope())
	require.Equal(t, writeReason, d.Reason, "a skill copy keeps the engine's own sentence")
	d = engineRead{raw: engineRoot + "/skills/runs/x/knowledge"}.decide(t, domain.ToolWrite, regularScope())
	require.Equal(t, writeReason, d.Reason, "the folder itself is not a copy")
}

func TestDecideRegular_AWriteToTheSharedFolderIsDeniedAndAReadIsLeftToRuntime(t *testing.T) {
	shared := engineRoot + "/shared/11111111-1111-4111-8111-111111111111/1-shot.png"
	for _, tool := range engineWriteTools {
		for _, raw := range []string{shared, "/System/Volumes/Data" + shared, engineRoot + "/SHARED/x/1-a.png"} {
			d := engineRead{raw: raw}.decide(t, tool, regularScope())

			require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: writeReason}, d, raw+" "+tool)
		}
	}
	for _, tool := range engineReadTools {
		require.Equal(t, domain.LeftToRuntime(), engineRead{raw: shared}.decide(t, tool, regularScope()), tool)
	}
}
