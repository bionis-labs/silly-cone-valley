package task_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func verifiedTaskOf(t *testing.T, goal domain.GoalID) domain.Task {
	t.Helper()
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	var ready domain.Task
	if goal == "" {
		created, _ := domain.CreateTask(id, project, contract, at)
		ready, _, err = created.MakeReady(at)
	} else {
		ready, _, err = domain.CreateGoalTask(id, project, goal, nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	}
	require.NoError(t, err)
	profile := codeProfile(t)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject(commitB, treeB)
	submitted, _, err := started.Submit("11111111-1111-4111-8111-111111111111", subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(id, g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	return verified
}

func TestViewOfTask_AVerifiedStandaloneTaskWaitsForTheOwnersApprovalButAVerifiedGoalTaskDoesNot(t *testing.T) {
	goal, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")

	require.Equal(t, task.AttentionApprove, task.ViewOfTask(verifiedTaskOf(t, "")).Attention)
	require.Empty(t, task.ViewOfTask(verifiedTaskOf(t, goal)).Attention)
}

func TestViewOfTask_EveryTaskHasAKindAndAStandaloneOrOldTaskIsCode(t *testing.T) {
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	project, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	goal, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	standalone, _ := domain.CreateTask(id, project, contract, at)
	document, _, err := domain.CreateGoalTask(id, project, goal, nil, domain.RoleArchitect, domain.KindDocument, domain.SizeS, 0, contract, at)
	require.NoError(t, err)

	require.Equal(t, "code", task.ViewOfTask(standalone).Kind)
	require.Equal(t, "code", task.ViewOfTask(verifiedTaskOf(t, goal)).Kind)
	require.Equal(t, "document", task.ViewOfTask(document).Kind)
}

func TestViewOfTask_AStalledCheckNeedsAttentionOnAVerifyingTaskAndOnAVerifiedGoalTask(t *testing.T) {
	goal, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	integrate, _ := domain.ParseGateID("integrate")

	stalled, _, err := verifiedTaskOf(t, goal).CheckStalled(integrate, "no jail", at)

	require.NoError(t, err)
	require.Equal(t, task.AttentionStalled, task.ViewOfTask(stalled).Attention)
	require.Empty(t, task.ViewOfTask(verifiedTaskOf(t, goal)).Attention)
}

func TestSnapshot_ActiveTaskOfRunFindsOnlyTheActiveTaskHoldingThatRun(t *testing.T) {
	const runID = "11111111-1111-4111-8111-111111111111"
	at := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	id, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	contract, err := domain.ParseContract(domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, project, contract, at)
	ready, _, err := created.MakeReady(at)
	require.NoError(t, err)
	base, _ := domain.ParseGitHash(commitA)
	active, _, err := ready.Start("erlich", runID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	require.NoError(t, err)

	board := task.Snapshot{Tasks: []domain.Task{ready, active, verifiedTaskOf(t, "")}}

	found, ok := board.ActiveTaskOfRun(runID)
	require.True(t, ok)
	require.Equal(t, id, found.ID())

	_, ok = board.ActiveTaskOfRun("22222222-2222-4222-8222-222222222222")
	require.False(t, ok)

	_, ok = task.Snapshot{Tasks: []domain.Task{verifiedTaskOf(t, "")}}.ActiveTaskOfRun(runID)
	require.False(t, ok, "a task past its run does not hold it")
}
