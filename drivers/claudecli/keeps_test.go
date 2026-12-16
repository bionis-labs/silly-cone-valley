package claudecli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const observedAsk = `{"subtype":"can_use_tool","tool_name":"Bash","display_name":"Bash","input":{"command":"touch probe-a.txt"},"description":"Create a file",
"permission_suggestions":[
{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"touch probe-a.txt"}],"behavior":"allow","destination":"localSettings"},
{"type":"addDirectories","directories":["/tmp/x"],"destination":"session"},
{"type":"setMode","mode":"acceptEdits","destination":"session"}],
"blocked_path":"/tmp/x","tool_use_id":"toolu_1"}`

type keepingController struct {
	stubController
	asked  run.ToolRequest
	answer run.Approval
}

func (c *keepingController) Approve(_ context.Context, req run.ToolRequest) (run.Approval, error) {
	c.asked = req
	return c.answer, nil
}

func askWith(t *testing.T, raw string, answer run.Approval) (run.ToolRequest, map[string]any) {
	t.Helper()
	controller := &keepingController{answer: answer}
	s := &session{spec: run.SessionSpec{ID: "run-1", Controller: controller}}
	result, err := s.approve(t.Context(), jsontext.Value(raw))
	require.NoError(t, err)
	encoded, err := json.Marshal(result)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	return controller.asked, decoded
}

func TestApprove_TheCLIsAllowRuleSuggestionsReachTheCardAndNothingElseOfThem(t *testing.T) {
	asked, _ := askWith(t, observedAsk, run.Approval{Allow: true})

	require.Equal(t, []string{"Bash(touch probe-a.txt)"}, asked.Rules)
}

func TestApprove_ARequestThatSaysNoPersistentRuleOffersNoRules(t *testing.T) {
	suppressed := `{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"x"},"suppress_always_allow_rule":true,
"permission_suggestions":[{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"x"}],"behavior":"allow","destination":"localSettings"}],"tool_use_id":"toolu_1"}`
	plain := `{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"x"},"tool_use_id":"toolu_1"}`

	none, _ := askWith(t, suppressed, run.Approval{Allow: true})
	missing, _ := askWith(t, plain, run.Approval{Allow: true})

	require.Empty(t, none.Rules)
	require.Empty(t, missing.Rules)
}

func TestApprove_AKeptAllowAnswersWithTheRulesForTheSessionOrTheProjectsLocalSettings(t *testing.T) {
	rules := []string{"Bash(touch probe-a.txt)", "Read", "Bash(echo (x))"}
	want := []any{map[string]any{"toolName": "Bash", "ruleContent": "touch probe-a.txt"}, map[string]any{"toolName": "Read"}, map[string]any{"toolName": "Bash", "ruleContent": "echo (x)"}}

	for keep, destination := range map[domain.ApprovalKeep]string{domain.KeepTask: "session", domain.KeepAlways: "localSettings"} {
		_, answer := askWith(t, observedAsk, run.Approval{Allow: true, Keep: keep, Rules: rules})

		require.Equal(t, "allow", answer["behavior"])
		require.Equal(t, []any{map[string]any{"type": "addRules", "rules": want, "behavior": "allow", "destination": destination}}, answer["updatedPermissions"], keep)
	}
}

func TestApprove_AnAllowOnceOrADenyAnswersWithNoPermissionUpdate(t *testing.T) {
	_, once := askWith(t, observedAsk, run.Approval{Allow: true, Rules: []string{"Bash(touch probe-a.txt)"}})
	_, denied := askWith(t, observedAsk, run.Approval{Message: "no", Keep: domain.KeepAlways, Rules: []string{"Bash(touch probe-a.txt)"}})

	require.NotContains(t, once, "updatedPermissions")
	require.Equal(t, "deny", denied["behavior"])
	require.NotContains(t, denied, "updatedPermissions")
}

func TestSessionArgs_TheRulesKeptForATaskAreOneSettingsObjectSoNoRuleIsSplitOrWidened(t *testing.T) {
	rules := []string{`Bash(echo "$(date)" >> log && touch b.txt)`, "Bash(mkdir -p a,b)", "Bash(ls Edit Bash)"}
	settingsOf := func(args []string) string {
		require.Equal(t, 1, strings.Count(strings.Join(args, "\x00"), "--settings"), "a second --settings would replace the first")
		return args[slices.Index(args, "--settings")+1]
	}

	own := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true, Allowed: rules}, "")
	plain := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, Allowed: rules}, "")

	require.NotContains(t, own, "--allowedTools")
	require.NotContains(t, plain, "--allowedTools")
	require.JSONEq(t, `{"permissions":{"allow":["Bash(echo \"$(date)\" >> log && touch b.txt)","Bash(mkdir -p a,b)","Bash(ls Edit Bash)"]}}`, settingsOf(own))
	require.JSONEq(t, `{"disableAllHooks":true,"permissions":{"allow":["Bash(echo \"$(date)\" >> log && touch b.txt)","Bash(mkdir -p a,b)","Bash(ls Edit Bash)"]}}`, settingsOf(plain))
	require.NotContains(t, sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true}, ""), "--settings")
	require.Equal(t, `{"disableAllHooks":true}`, settingsOf(sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true}, "")))
}

func TestSessionArgs_AFolderWhoseClaudeMDMustNotLoadIsExcludedInTheOneSettingsObject(t *testing.T) {
	excludes := []string{"/home/me/repo/.scv/shared/**"}
	settingsOf := func(args []string) string { return args[slices.Index(args, "--settings")+1] }

	own := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, OwnSetup: true, Excludes: excludes}, "")
	plain := sessionArgs(run.SessionSpec{ID: "run-1", Model: "opus", Regular: true, Excludes: excludes, Allowed: []string{"Bash(make)"}}, "")

	require.JSONEq(t, `{"claudeMdExcludes":["/home/me/repo/.scv/shared/**"]}`, settingsOf(own))
	require.JSONEq(t, `{"disableAllHooks":true,"permissions":{"allow":["Bash(make)"]},"claudeMdExcludes":["/home/me/repo/.scv/shared/**"]}`, settingsOf(plain))
}
