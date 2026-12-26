package land_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

const webRepository = "/home/me/web"

func newRootsRig(t *testing.T) *rig {
	t.Helper()
	store := memory.NewStore()
	name, _ := domain.ParseName("Site")
	home, _ := domain.ParseRepository("/home/me/repo")
	web, _ := domain.ParseRepository(webRepository)
	branch, _ := domain.ParseBranch("main")
	projectID, _ := domain.ParseProjectID("5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	project, _ := domain.AddProject(projectID, name, domain.NewRepositoryRoot("repo", home, branch), at)
	project, _, err := project.AddRoot(domain.NewRepositoryRoot("web", web, branch), at)
	require.NoError(t, err)
	require.NoError(t, store.SaveProject(t.Context(), project))
	id, _ := domain.ParseTaskID(taskUID)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Add rate limiting", Objective: "429 over the limit.", Criteria: []string{"returns 429"}})
	require.NoError(t, err)
	created, _ := domain.CreateTask(id, projectID, contract, at)
	ready, _, _ := created.MakeReady(at)
	base, _ := domain.ParseGitHash(commitA)
	started, _, err := ready.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}, {Root: "web", Commit: base}}), at)
	require.NoError(t, err)
	homeWork, _ := domain.ParseSubject(commitB, treeB)
	webWork, _ := domain.ParseSubject(treeB, commitB)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: homeWork}, {Root: "web", Subject: webWork}})
	require.NoError(t, err)
	submitted, _, err := started.SubmitDelivery(runUID, delivery, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "done"}}, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), submitted))
	profile := domain.ProfileFor(domain.KindCode, project.Roots(), domain.ReviewChoice{})
	receipts := receiptsFor(t, submitted, profile, func(int) string { return "" })
	for _, receipt := range receipts {
		require.NoError(t, store.SaveReceipt(t.Context(), receipt))
	}
	verified, _, err := submitted.Settle(profile, receipts, at)
	require.NoError(t, err)
	require.NoError(t, store.SaveTask(t.Context(), verified))
	l := &lander{}
	return &rig{svc: land.New(store, l, env{}), store: store, lander: l, task: verified}
}

func TestApprove_APushThatFailsInOneRootLeavesTheTaskVerifiedAndTheNextApprovalPushesEveryRoot(t *testing.T) {
	r := newRootsRig(t)
	r.lander.failIn = map[string]error{webRepository: errors.New("remote rejected the push")}

	_, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.ErrorContains(t, err, "remote rejected the push")
	require.ErrorContains(t, err, "of the root web")
	stored, err := r.store.GetTask(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, stored.State())
	require.Empty(t, stored.Landings())
	require.Len(t, r.lander.reqs, 2, "the home root was pushed before the web root failed")

	delete(r.lander.failIn, webRepository)
	got, err := r.svc.Approve(t.Context(), taskUID, domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, "done", got.Task.State)
	stored, err = r.store.GetTask(t.Context(), r.task.ID())
	require.NoError(t, err)
	landings := stored.Landings()
	require.Len(t, landings, 2)
	require.Equal(t, []domain.RootID{"repo", "web"}, []domain.RootID{landings[0].Root, landings[1].Root})
	require.Equal(t, []string{"/home/me/repo", webRepository}, []string{r.lander.reqs[2].Repository.String(), r.lander.reqs[3].Repository.String()}, "the retry pushes the home root again, a no-op on the remote")
}
