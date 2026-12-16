package domain_test

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func askCard(id, command string, keeps ...domain.ApprovalKeep) domain.ApprovalRequest {
	req := request(id)
	req.Input = []byte(`{"command":"` + command + `"}`)
	req.Cause = domain.CauseRuntimeAsk
	req.Rules = []string{"Bash(" + command + ")"}
	req.Keeps = keeps
	return req
}

func TestApprovalKeep_ACardOfTheOwnersClaudeSettingsOffersTheKeepsItWasGivenWithTheCLIsRules(t *testing.T) {
	r, events, err := runIn(t, domain.RunStateLive).OpenApproval(askCard("a", "touch x.txt", domain.KeepAlways, domain.KeepTask), at)

	require.NoError(t, err)
	card := r.OpenApprovals()[0]
	require.Equal(t, []domain.ApprovalKeep{domain.KeepTask, domain.KeepAlways}, card.Keeps())
	require.Equal(t, []string{"Bash(touch x.txt)"}, card.Rules())
	opened := events[0].(domain.ApprovalOpened)
	require.Equal(t, []string{"Bash(touch x.txt)"}, opened.Rules)
	require.Equal(t, []domain.ApprovalKeep{domain.KeepTask, domain.KeepAlways}, opened.Keeps)
}

func TestApprovalKeep_NothingIsOfferedForAPushAnEngineCardNoRulesOrRulesThatAreNotClean(t *testing.T) {
	push := askCard("a", "git push origin main", domain.KeepTask, domain.KeepAlways)
	none := askCard("a", "touch x.txt", domain.KeepTask)
	none.Rules = nil
	control := askCard("a", "touch x.txt", domain.KeepTask)
	control.Rules = []string{"Bash(touch\nx)"}
	long := askCard("a", "touch x.txt", domain.KeepTask)
	long.Rules = []string{strings.Repeat("r", 501)}
	unasked := askCard("a", "touch x.txt")
	hidden := askCard("a", "touch x.txt", domain.KeepTask, domain.KeepAlways)
	input, err := json.Marshal(map[string]string{"command": heredocThenPush})
	require.NoError(t, err)
	hidden.Input = input
	hidden.Rules = []string{"Bash(git commit:*)"}
	pushRule := askCard("a", "touch x.txt", domain.KeepTask, domain.KeepAlways)
	pushRule.Rules = []string{"Bash(touch x.txt)", "Bash(git push:*)"}
	unreadRule := askCard("a", "touch x.txt", domain.KeepTask, domain.KeepAlways)
	unreadRule.Rules = []string{"Bash(echo 'x)"}

	for name, req := range map[string]domain.ApprovalRequest{"a push": push, "no rules": none, "a control character": control, "too long": long, "no keeps asked": unasked, "a push the lexer cannot read": hidden, "a rule that pushes": pushRule, "a rule the lexer cannot read": unreadRule} {
		r, _, err := runIn(t, domain.RunStateLive).OpenApproval(req, at)
		require.NoError(t, err, name)
		card := r.OpenApprovals()[0]
		require.Empty(t, card.Keeps(), name)
		require.Empty(t, card.Rules(), name)
		_, _, err = r.DecideKeeping(card.ID(), domain.ApprovalAllowed, domain.KeepTask, "", at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestApprovalKeep_AKeptAllowRecordsTheKeepAndTheRulesAndOnlyAnOfferedKeepIsTaken(t *testing.T) {
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(askCard("a", "touch x.txt", domain.KeepTask), at)
	require.NoError(t, err)
	id := r.OpenApprovals()[0].ID()

	_, _, err = r.DecideKeeping(id, domain.ApprovalAllowed, domain.KeepAlways, "", at)
	require.ErrorIs(t, err, domain.ErrInvalid, "always was not offered")
	_, _, err = r.DecideKeeping(id, domain.ApprovalDenied, domain.KeepTask, "", at)
	require.ErrorIs(t, err, domain.ErrInvalid, "a deny is never kept")
	decided, events, err := r.DecideKeeping(id, domain.ApprovalAllowed, domain.KeepTask, "", at)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.ApprovalDecided{RunID: r.ID(), ApprovalID: id, ToolUseID: "toolu_a", Decision: domain.ApprovalAllowed, Keep: domain.KeepTask, Rules: []string{"Bash(touch x.txt)"}, At: at}}, events)
	require.Equal(t, domain.KeepTask, decided.Snapshot().Approvals[0].Keep)
	require.Equal(t, []string{"Bash(touch x.txt)"}, domain.KeptRules([]domain.Approval{restored(t, decided)}, domain.KeepTask))
	require.Empty(t, domain.KeptRules([]domain.Approval{restored(t, decided)}, domain.KeepAlways))
}

func TestApprovalKeep_APlainAllowOfAnOfferingCardKeepsNothing(t *testing.T) {
	r, _, err := runIn(t, domain.RunStateLive).OpenApproval(askCard("a", "touch x.txt", domain.KeepTask), at)
	require.NoError(t, err)

	decided, events, err := r.DecideKeeping(r.OpenApprovals()[0].ID(), domain.ApprovalAllowed, "", "", at)

	require.NoError(t, err)
	require.Empty(t, events[0].(domain.ApprovalDecided).Rules)
	require.Empty(t, domain.KeptRules(decided.Approvals(), domain.KeepTask))
}

func TestApprovalKeep_ParseKnowsOnceTaskAndAlways(t *testing.T) {
	for _, s := range []string{"", "task", "always"} {
		got, err := domain.ParseApprovalKeep(s)
		require.NoError(t, err)
		require.Equal(t, domain.ApprovalKeep(s), got)
	}
	_, err := domain.ParseApprovalKeep("forever")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

const heredocThenPush = "git commit -m \"$(cat <<'EOF'\nIt's done\nEOF\n)\" && git push origin HEAD"

func restored(t *testing.T, r domain.Run) domain.Approval {
	t.Helper()
	back, err := domain.RestoreRun(r.Snapshot())
	require.NoError(t, err)
	return back.Approvals()[0]
}
