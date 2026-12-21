package bridges_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func TestNew_AGoalThatFinishesWithNothingToPushIsPublishedAndTheTrackerKeepsAGoalUpdateOfIt(t *testing.T) {
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), teamOf(t, t.TempDir()), logger, bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	at := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	name, _ := domain.ParseName("P")
	repository, _ := domain.ParseRepository("/home/me/repo")
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, projectEvents := domain.AddProject(projectID, name, domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch), at)
	require.NoError(t, store.SaveProject(t.Context(), project, projectEvents...))
	goalID, _ := domain.ParseGoalID("9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	taskID, _ := domain.ParseTaskID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a77")
	brief, _ := domain.ParseBrief("Compare libraries\nand write it up")
	root, _ := domain.ParseGitHash("a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1")
	goal, goalEvents := domain.SubmitGoal(goalID, projectID, brief, []domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: root}}, at)
	require.NoError(t, store.SaveGoal(t.Context(), goal, goalEvents...))
	plan, err := domain.ParsePlan(domain.PlanInput{Rationale: "one", Items: []domain.PlanItemInput{{
		Key: "a", Role: "builder", Size: "S", Contract: domain.ContractInput{Title: "A", Objective: "o", Criteria: []string{"c"}},
		Review: domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}}})
	require.NoError(t, err)
	_, err = store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		proposed, _, err := g.Propose(plan, at)
		if err != nil {
			return g, nil, err
		}
		return proposed.Approve([]domain.TaskID{taskID}, at)
	})
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Compare libraries", Objective: "o", Criteria: []string{"c"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID, projectID, goalID, nil, domain.RoleResearcher, domain.KindResearch, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	profile := domain.ProfileFor(domain.KindResearch, nil, domain.ReviewChoice{})
	base, _ := domain.ParseGitHash("d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4d4")
	run := domain.RunID("11111111-1111-4111-8111-111111111111")
	started, _, err := created.Start("laurie", run, domain.NewPin([]domain.RootCommit{{Root: domain.RootIDOf(repository), Commit: base}}), at)
	require.NoError(t, err)
	subject, _ := domain.ParseSubject("b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2b2", "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3")
	submitted, _, err := started.Submit(run, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "c1"}}, at)
	require.NoError(t, err)
	var receipts []domain.Receipt
	for _, g := range profile.Gates() {
		receipt, err := domain.NewReceipt(taskID, g.ID(), subject, domain.VerdictPass, nil, at, at)
		require.NoError(t, err)
		receipts = append(receipts, receipt)
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	record, err := domain.ParseRecordID("research/compare-libraries")
	require.NoError(t, err)
	published, _, err := verified.Publish(record, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), published))
	require.Empty(t, b.Finished.Fresh())

	_, err = b.Integrate.Ready(t.Context(), goalID)

	require.NoError(t, err)
	require.Equal(t, []domain.NeedDoneFact{{Key: "done:" + goalID.String(), Line: "Compare libraries was published.", Href: "#/goals/" + goalID.String()}}, b.Finished.Fresh())
}
