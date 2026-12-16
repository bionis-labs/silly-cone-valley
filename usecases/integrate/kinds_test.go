package integrate_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (r *rig) verifiedDocument(t *testing.T, goal domain.Goal, n int) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Contract", Objective: "write it", Criteria: []string{"it is written"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	started, _, err := created.Start("richard", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}}), at)
	require.NoError(t, err)
	submitted, _, err := started.Submit(runUID, subject(100+n, 600+n), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, receipts := r.settle(t, submitted)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	r.saveReceipts(t, receipts)
	return verified
}

func TestIntegrate_AVerifiedDocumentTaskIsMergedIntoTheGoalBranchLikeCode(t *testing.T) {
	r := newRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.verifiedDocument(t, goal, 1)

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Equal(t, 1, r.git.mergeCalls[taskID(1)])
	require.Len(t, r.git.named("advance"), 1)
}
