package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestDecide_AConfinedRunMayUseOnlyThisAppsOwnGatewayTools(t *testing.T) {
	for _, tool := range []string{"mcp__scv__work_submit", "mcp__scv__room_say", domain.WebFetchTool} {
		require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictAllow, Tier: domain.TierT0, Reason: "a tool of this app's own gateway"}, domain.Decide(tool), tool)
	}
	for _, tool := range []string{domain.ToolRead, domain.ToolBash, domain.ToolAgent, "WebSearch", "NotebookEdit", "mcp__scvx__work_submit", "mcp__other__anything", "scv__work_submit"} {
		require.Equal(t, domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: "this run was started without the tool " + tool}, domain.Decide(tool), tool)
	}
}

func TestParseToolCall_ListsThePathOfEachWriteTool(t *testing.T) {
	tests := []struct {
		tool, input string
		paths       []string
	}{
		{domain.ToolEdit, `{"file_path":"/a/b","old_string":"x","new_string":"y"}`, []string{"/a/b"}},
		{domain.ToolWrite, `{"file_path":"/a/b","content":"x"}`, []string{"/a/b"}},
		{domain.ToolMultiEdit, `{"file_path":"/a/b","edits":[]}`, []string{"/a/b"}},
		{domain.ToolNotebookEdit, `{"notebook_path":"a.ipynb"}`, []string{"a.ipynb"}},
		{domain.ToolBash, `{"command":"ls"}`, nil},
		{domain.ToolRead, `{"file_path":"/a/b"}`, nil},
	}
	for _, tt := range tests {
		call, err := domain.ParseToolCall(tt.tool, []byte(tt.input))
		require.NoError(t, err, tt.input)
		require.Equal(t, tt.paths, call.Paths(), tt.input)
	}
}

func TestParseToolCall_ReadsTheTextOfACommand(t *testing.T) {
	for tool, input := range map[string]string{
		domain.ToolBash: `{"command":"ls -la"}`, domain.ToolMonitor: `{"command":"ls -la"}`, domain.ToolWorkflow: `{"script":"ls -la"}`,
	} {
		call, err := domain.ParseToolCall(tool, []byte(input))
		require.NoError(t, err, tool)
		require.Equal(t, "ls -la", call.Command(), tool)
	}
	for _, input := range []string{`{"command":"ls","dangerouslyDisableSandbox":true}`, `{"command":"ls","dangerouslyDisableSandbox":"false"}`, `{"command":"ls","dangerouslyDisableSandbox":null}`} {
		call, err := domain.ParseToolCall(domain.ToolBash, []byte(input))
		require.NoError(t, err)
		require.True(t, call.LeavesSandbox(), input)
	}
	for _, input := range []string{`{"command":"ls","dangerouslyDisableSandbox":false}`, `{"command":"ls"}`} {
		call, err := domain.ParseToolCall(domain.ToolBash, []byte(input))
		require.NoError(t, err)
		require.False(t, call.LeavesSandbox(), input)
	}
}

func TestParseToolCall_RefusesInputThatIsNotWhatTheToolTakes(t *testing.T) {
	for _, tt := range []struct{ tool, input string }{
		{domain.ToolWrite, `not json`}, {domain.ToolWrite, `{}`}, {domain.ToolWrite, `{"file_path":""}`}, {domain.ToolWrite, `{"file_path":3}`},
		{domain.ToolEdit, `[]`}, {domain.ToolNotebookEdit, `{"file_path":"a.ipynb"}`}, {domain.ToolBash, `{"command":""}`}, {domain.ToolBash, `{"cmd":"ls"}`}, {domain.ToolMonitor, `[]`},
	} {
		_, err := domain.ParseToolCall(tt.tool, []byte(tt.input))
		require.ErrorIs(t, err, domain.ErrInvalid, tt.tool+" "+tt.input)
	}
}

func TestParseToolCall_AToolThePoliciesDoNotJudgeIsNotParsed(t *testing.T) {
	call, err := domain.ParseToolCall("WebFetch", []byte(`garbage`))

	require.NoError(t, err)
	require.Empty(t, call.Paths())
	require.Empty(t, call.Command())
}

func TestExpandPath_FollowsWhatTheCLIDoesWithAPathBeforeTheToolSeesIt(t *testing.T) {
	tests := map[string]string{"~": "/home/me", "~/.ssh/id_rsa": "/home/me/.ssh/id_rsa", "~user/x": "~user/x", "src/a.go": "src/a.go", "/abs/x": "/abs/x", "a~b": "a~b"}
	for raw, want := range tests {
		got, err := domain.ExpandPath(raw, "/home/me")

		require.NoError(t, err, raw)
		require.Equal(t, want, got, raw)
	}
}

func TestExpandPath_RefusesWhatCannotBeTrusted(t *testing.T) {
	for _, raw := range []string{" /abs", "/abs ", "\t/abs", "\ufeff~/x", "~/x\n", "/abs/.. "} {
		_, err := domain.ExpandPath(raw, "/home/me")
		require.ErrorIs(t, err, domain.ErrInvalid, raw)
	}
	_, err := domain.ExpandPath("~/x", "")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestLexicalPath_MakesARelativePathAbsoluteAndClean(t *testing.T) {
	require.Equal(t, "/ws/run/src/a.go", domain.LexicalPath("src/./a.go", "/ws/run"))
	require.Equal(t, "/ws/other", domain.LexicalPath("../other", "/ws/run"))
	require.Equal(t, "/etc/hosts", domain.LexicalPath("/etc/../etc/hosts", "/ws/run"))
}
