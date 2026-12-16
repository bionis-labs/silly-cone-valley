package bridges

import (
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func goalWithTasks(t *testing.T, store *memory.Store, count int) domain.Goal {
	t.Helper()
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	project, events := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), fixtureAt)
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	brief, err := domain.ParseBrief("Add a thing")
	require.NoError(t, err)
	goalID, err := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	root, err := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	require.NoError(t, err)
	goal, goalEvents := domain.SubmitGoal(goalID, projectID, brief, []domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: root}}, fixtureAt)
	var items []domain.PlanItemInput
	var ids []domain.TaskID
	for n := 1; n <= count; n++ {
		ids = append(ids, fixtureTaskID(n))
		items = append(items, domain.PlanItemInput{Key: fmt.Sprintf("k%d", n), Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "T", Objective: "o", Criteria: []string{"c"}}, Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."}})
	}
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "because", Items: items})
	require.NoError(t, err)
	proposed, more, err := goal.Propose(plan, fixtureAt)
	require.NoError(t, err)
	approved, more2, err := proposed.Approve(ids, fixtureAt)
	require.NoError(t, err)
	require.NoError(t, store.SaveGoal(t.Context(), goal, goalEvents...))
	_, err = store.UpdateGoal(t.Context(), goalID, func(domain.Goal) (domain.Goal, []domain.Event, error) { return approved, append(more, more2...), nil })
	require.NoError(t, err)
	profile := fixtureProfile(t)
	submitted := submittedTask(t, 1)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), submitted.Submitted(), domain.VerdictPass, nil, fixtureAt, fixtureAt.Add(time.Second))
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, fixtureAt)
	require.NoError(t, err)
	done, _, err := verified.Merged(fixtureAt)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), done))
	for n := 2; n <= count; n++ {
		open, _, err := domain.CreateGoalTask(fixtureTaskID(n), projectID, goalID, nil, "", domain.KindCode, domain.SizeS, 0, fixtureContract(t), fixtureAt)
		require.NoError(t, err)
		require.NoError(t, store.SaveTask(t.Context(), open))
	}
	return approved
}

func TestCancellingTheLastOpenTaskOfAGoalMakesTheGoalReadyToShipAtOnce(t *testing.T) {
	store := memory.NewStore()
	goal := goalWithTasks(t, store, 2)
	b, err := New(t.Context(), teamConfig(t, t.TempDir()), slog.New(slog.DiscardHandler), WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	got, err := store.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, got.State())

	_, err = b.Task.Cancel(t.Context(), fixtureTaskID(2).String())

	require.NoError(t, err)
	got, err = store.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, got.State())
}

func TestCancellingATaskWhileAnotherOfTheGoalIsStillOpenLeavesTheGoalRunning(t *testing.T) {
	store := memory.NewStore()
	goal := goalWithTasks(t, store, 3)
	b, err := New(t.Context(), teamConfig(t, t.TempDir()), slog.New(slog.DiscardHandler), WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })

	_, err = b.Task.Cancel(t.Context(), fixtureTaskID(2).String())

	require.NoError(t, err)
	got, err := store.GetGoal(t.Context(), goal.ID())
	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, got.State(), "the third task is still open")
}
