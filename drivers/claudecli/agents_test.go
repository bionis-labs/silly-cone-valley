package claudecli

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestSessionArgs_ASubagentTheEngineDefinesIsPassedAsAgentsJSON(t *testing.T) {
	spec := run.SessionSpec{ID: "run-1", Session: "session-1", Model: "opus", Tools: []string{"Read", "Agent"}, Agents: []run.AgentSpec{
		{Name: "fresh-reviewer", Description: "d", Prompt: "p", Model: "opus", Tools: []string{"Read", "Grep"}},
	}}

	args := sessionArgs(spec, "")

	at := slices.Index(args, "--agents")
	require.GreaterOrEqual(t, at, 0)
	var defined map[string]struct {
		Description string   `json:"description"`
		Prompt      string   `json:"prompt"`
		Model       string   `json:"model"`
		Tools       []string `json:"tools"`
	}
	require.NoError(t, json.Unmarshal([]byte(args[at+1]), &defined))
	require.Equal(t, []string{"Read", "Grep"}, defined["fresh-reviewer"].Tools)
	require.Equal(t, "opus", defined["fresh-reviewer"].Model)
	require.Equal(t, "session-1", args[slices.Index(args, "--session-id")+1])
}

func TestSessionArgs_ASubagentWithNoModelLeavesTheModelOutSoTheCLIKeepsTheParents(t *testing.T) {
	args := sessionArgs(run.SessionSpec{ID: "run-1", Tools: []string{"Read", "Agent"}, Agents: []run.AgentSpec{{Name: "fresh-reviewer", Description: "d", Prompt: "p", Tools: []string{"Read"}}}}, "")

	var defined map[string]map[string]any
	require.NoError(t, json.Unmarshal([]byte(args[slices.Index(args, "--agents")+1]), &defined))
	require.NotContains(t, defined["fresh-reviewer"], "model")
}

func TestSessionArgs_NoSubagentsMeansNoAgentsFlag(t *testing.T) {
	require.NotContains(t, sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Tools: []string{"Read"}}, ""), "--agents")
}

func TestSplitTools_TheCLIsTaskToolIsTheEnginesAgentTool(t *testing.T) {
	builtin, foreign := splitTools([]string{"Read", "Task", "mcp__scv__review_verdict"}, true)

	require.Equal(t, []string{"Read", "Agent"}, builtin)
	require.Empty(t, foreign)
}

func TestSessionArgs_ACompactionWindowIsPassedOnlyWhenSet(t *testing.T) {
	with := sessionArgs(run.SessionSpec{ID: "run-1", Model: "sonnet", Tools: []string{"Read"}, Autocompact: 200000}, "")
	without := sessionArgs(run.SessionSpec{ID: "run-1", Model: "sonnet", Tools: []string{"Read"}}, "")

	require.Equal(t, "200000", with[slices.Index(with, "--autocompact")+1])
	require.NotContains(t, without, "--autocompact")
}
