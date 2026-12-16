package bridges

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func verifiedTask(t *testing.T, inAGoal bool) domain.Task {
	t.Helper()
	submitted := submittedTask(t, 1)
	if !inAGoal {
		created, _ := domain.CreateTask(fixtureTaskID(1), submitted.ProjectID(), fixtureContract(t), fixtureAt)
		ready, _, err := created.MakeReady(fixtureAt)
		require.NoError(t, err)
		base, err := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
		require.NoError(t, err)
		started, _, err := ready.Start("erlich", "11111111-1111-4111-8111-111111111111", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), fixtureAt)
		require.NoError(t, err)
		submitted, _, err = started.Submit("11111111-1111-4111-8111-111111111111", submitted.Submitted(), []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, fixtureAt)
		require.NoError(t, err)
	}
	profile := fixtureProfile(t)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(submitted.ID(), g.ID(), submitted.Submitted(), domain.VerdictPass, nil, fixtureAt, fixtureAt.Add(time.Second))
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, fixtureAt)
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, verified.State())
	return verified
}

func storeWithAGoal(t *testing.T) (*memory.Store, domain.GoalID) {
	t.Helper()
	store := memory.NewStore()
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	id, err := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	require.NoError(t, err)
	project, events := domain.AddProject(id, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), fixtureAt)
	require.NoError(t, store.SaveProject(t.Context(), project, events...))
	brief, err := domain.ParseBrief("Add a thing")
	require.NoError(t, err)
	goalID := submittedTask(t, 1).GoalID()
	goal, events := domain.SubmitGoal(goalID, id, brief, nil, fixtureAt)
	require.NoError(t, store.SaveGoal(t.Context(), goal, events...))
	return store, goalID
}

func TestAskPlaces_AVerifiedTaskWaitsForItsNextRunOnlyWhenAGoalStillMergesIt(t *testing.T) {
	for name, c := range map[string]struct {
		task domain.Task
		open bool
	}{
		"a verified goal task can be sent back to its builder": {verifiedTask(t, true), true},
		"a verified standalone task only waits for the push":   {verifiedTask(t, false), false},
	} {
		t.Run(name, func(t *testing.T) {
			store, _ := storeWithAGoal(t)
			require.NoError(t, store.SaveTask(t.Context(), c.task))

			standing, err := askPlaces{store: store}.Standing(t.Context(), domain.AskOrigin{Persona: "erlich", In: domain.AskedInTask, Task: c.task.ID()})

			require.NoError(t, err)
			require.Equal(t, c.open, standing.Open)
		})
	}
}

func TestAskPlaces_PlanningIsOpenForAnAnswerOnlyUntilThePlanFailed(t *testing.T) {
	store, goalID := storeWithAGoal(t)
	places := askPlaces{store: store}
	origin := domain.AskOrigin{Persona: "erlich", In: domain.AskedInPlanning, Goal: goalID}

	planning, err := places.Standing(t.Context(), origin)
	require.NoError(t, err)
	require.True(t, planning.Open)

	_, err = store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.PlanFailed("the host ended its turn without proposing a plan", fixtureAt)
	})
	require.NoError(t, err)
	failed, err := places.Standing(t.Context(), origin)
	require.NoError(t, err)
	require.False(t, failed.Open)
}
