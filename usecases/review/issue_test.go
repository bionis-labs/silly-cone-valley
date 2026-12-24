package review_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
)

func requireMarked(t *testing.T, got string) {
	t.Helper()
	begin, text, end := strings.Index(got, " BEGIN =====\n"), strings.Index(got, "Add a /version endpoint"), strings.Index(got, " END =====\n")
	require.Contains(t, got, "===== ISSUE ")
	require.True(t, begin >= 0 && begin < text && text < end, got)
}

func TestReviewerOfAnIssueGoal_ReadsTheGoalAsMarkedDataAndKeepsTheVerdictSteps(t *testing.T) {
	r := newRig(t)
	plain := r.goal(t, goalUID, 1)
	snapshot := plain.Snapshot()
	snapshot.Issue = "https://github.com/o/r/issues/7"
	goal, err := domain.RestoreGoal(snapshot)
	require.NoError(t, err)
	tk := r.goalTask(t, goal, 1, "dinesh", "submitted")

	requireMarked(t, review.BuildReviewPrompt(tk, goal, gateOf(t, tk, "full"), nil))

	huge, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: strings.Repeat("o", 4000), Criteria: []string{strings.Repeat("c", 500), strings.Repeat("d", 500)}, Constraints: []string{strings.Repeat("k", 500)}})
	require.NoError(t, err)
	big, _, err := domain.CreateGoalTask(taskID(2), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, huge, at)
	require.NoError(t, err)
	long := snapshot
	long.Brief = "Add a /version endpoint\n" + strings.Repeat("words ", 600)
	longGoal, err := domain.RestoreGoal(long)
	require.NoError(t, err)
	got := review.BuildReviewPrompt(big, longGoal, gateOf(t, tk, "full"), nil)
	requireMarked(t, got)
	require.Contains(t, got, "ONCE with your verdict")
	require.Contains(t, got, "Categories:")
	_, err = domain.ParsePrompt(got)
	require.NoError(t, err)

	var brief review.Brief
	r.whileReviewing(t, r.request(t, tk, goal), func(agent review.Agent, id domain.RunID) {
		brief, err = agent.Brief(context.Background(), id)
		require.NoError(t, err)
	})
	requireMarked(t, brief.Goal)
}
