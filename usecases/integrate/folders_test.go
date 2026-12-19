package integrate_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const notes domain.RootID = "notes"

func newFolderRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	folder, err := domain.ParseRepository("/home/me/notes")
	require.NoError(t, err)
	r.project, err = r.store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return p.AddRoot(domain.NewFolderRoot(notes, folder), at)
	})
	require.NoError(t, err)
	return r
}

func (r *rig) folderTask(t *testing.T, goal domain.Goal, n int, repo domain.Subject) domain.Task {
	t.Helper()
	contract, err := domain.ParseContract(domain.ContractInput{Title: fmt.Sprintf("Part %d", n), Objective: "do it", Criteria: []string{"it works"}})
	require.NoError(t, err)
	created, _, err := domain.CreateGoalTask(taskID(n), r.project.ID(), goal.ID(), nil, "", domain.KindCode, domain.SizeS, 0, contract, at)
	require.NoError(t, err)
	before, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plan.md", Size: 1, ModTime: 1, Mode: 0o644}})
	require.NoError(t, err)
	after, err := domain.NewManifest([]domain.ManifestEntry{{Path: "plan.md", Size: int64(n + 1), ModTime: int64(n + 1), Mode: 0o644}})
	require.NoError(t, err)
	changes := before.Diff(after)
	started, _, err := created.Start("erlich", runUID, domain.NewPin([]domain.RootCommit{{Root: r.project.Home().ID(), Commit: hash(startTip)}, {Root: notes, Commit: before.Digest()}}), at)
	require.NoError(t, err)
	delivery, err := domain.NewDelivery([]domain.RootSubject{{Root: r.project.Home().ID(), Subject: repo}, {Root: notes, Subject: domain.FolderSubject(after, changes), Changes: changes}})
	require.NoError(t, err)
	submitted, _, err := started.SubmitDelivery(runUID, delivery, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
	require.NoError(t, err)
	verified, receipts := r.settle(t, submitted)
	require.NoError(t, r.store.SaveTask(t.Context(), verified))
	r.saveReceipts(t, receipts)
	return verified
}

func TestIntegrate_AMixedGoalMergesAndShipsOnlyItsRepositoryAndAFolderOnlyTaskIsMergedWithNoGitAtAll(t *testing.T) {
	r := newFolderRig(t)
	goal := r.runningGoal(t, goalUID, 1, 2)
	r.folderTask(t, goal, 1, subject(101, 601))
	r.folderTask(t, goal, 2, domain.Subject{})

	first, err := r.svc.Integrate(t.Context(), taskID(1))
	require.NoError(t, err)
	opened := len(r.git.named("open"))
	second, err := r.svc.Integrate(t.Context(), taskID(2))
	require.NoError(t, err)

	require.Equal(t, domain.TaskStateDone, first.State())
	require.Equal(t, domain.TaskStateDone, second.State())
	require.Len(t, r.git.named("open"), opened, "a task that changed only a folder opens no goal branch")
	require.Len(t, r.git.named("advance "), 1, "only the repository's goal branch moved")
	require.Equal(t, domain.GoalStateReadyToShip, r.goal(t, goalUID).State())

	shipped, err := r.svc.Ship(t.Context(), goal.ID(), domain.StageDraftPR)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateShipped, shipped.Goal.State())
	require.Len(t, r.lander.reqs, 1, "the folder root is never pushed")
	require.Equal(t, "/home/me/repo", r.lander.reqs[0].Repository.String())
}

func TestIntegrate_AGoalWhoseTasksChangedOnlyFoldersEndsPublishedWithNothingToPush(t *testing.T) {
	r := newFolderRig(t)
	goal := r.runningGoal(t, goalUID, 1)
	r.folderTask(t, goal, 1, domain.Subject{})

	got, err := r.svc.Integrate(t.Context(), taskID(1))

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateDone, got.State())
	require.Empty(t, r.git.named("advance "))
	shipped := r.goal(t, goalUID)
	require.Equal(t, domain.GoalStateShipped, shipped.State())
	require.True(t, shipped.Published())
	require.Empty(t, r.lander.reqs)
}
