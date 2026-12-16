package work_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

const additionalClaudeMD = "CLAUDE_CODE_ADDITIONAL_DIRECTORIES_CLAUDE_MD=1"

func twoRootProject(t *testing.T, one domain.Project) domain.Project {
	t.Helper()
	repository, err := domain.ParseRepository("/home/me/web")
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("trunk")
	two, _, err := one.AddRoot(domain.NewRepositoryRoot("web", repository, branch), at)
	require.NoError(t, err)
	return two
}

func TestTaskRunOf_EveryOtherRootIsAnAddedFolderWhoseClaudeMDLoads(t *testing.T) {
	r := newRig(t)
	task := r.readyTask(t)
	author := domain.Cast()[0]

	one := work.TaskRunOf(run.GatewayAccess{}, work.PlaceOf(task, r.project), author, nil)
	two := work.TaskRunOf(run.GatewayAccess{}, work.PlaceOf(task, twoRootProject(t, r.project)), author, nil)

	require.Equal(t, []string{"/home/me/repo/.scv/shared"}, one.AddDirs)
	require.NotContains(t, one.Env, additionalClaudeMD)
	require.Equal(t, []string{"/home/me/repo/.scv/shared", "/home/me/web/.scv/worktrees/" + taskUID}, two.AddDirs)
	require.Contains(t, two.Env, additionalClaudeMD)
	require.Empty(t, one.Excludes)
	require.Equal(t, []string{"/home/me/repo/.scv/shared/**"}, two.Excludes, "the shared folder's CLAUDE.md never loads")
	require.Equal(t, []domain.RootPlace{
		{Root: "repo", Folder: "/home/me/repo/.scv/worktrees/" + taskUID, Branch: task.Branch()},
		{Root: "web", Folder: "/home/me/web/.scv/worktrees/" + taskUID, Branch: task.Branch()},
	}, two.Roots)
}

func (r *rig) startedOnTwoRoots(t *testing.T) domain.Task {
	t.Helper()
	started := r.started(t)
	_, err := r.store.UpdateProject(t.Context(), r.project.ID(), func(p domain.Project) (domain.Project, []domain.Event, error) {
		return twoRootProject(t, p), nil, nil
	})
	require.NoError(t, err)
	snap := started.Snapshot()
	snap.Pin = domain.NewPin(append(started.Pin().Bases(), domain.RootCommit{Root: "web", Commit: started.Pin().Base("")}))
	moved, err := domain.RestoreTask(snap)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), moved))
	return moved
}

func TestSubmit_ATaskOfTwoRootsHandsInEveryRootsHeadAndARootStillAtItsBaseIsUnchanged(t *testing.T) {
	r := newRig(t)
	started := r.startedOnTwoRoots(t)
	unchanged, _ := domain.ParseSubject(started.Pin().Base("").String(), treeB)
	r.source.heads = map[string]domain.Subject{"/home/me/repo": unchanged}

	got, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.NoError(t, err)
	stored := r.stored(t, started.ID())
	require.Equal(t, domain.TaskStateVerifying, stored.State())
	require.Equal(t, []domain.RootSubject{{Root: "repo"}, {Root: "web", Subject: r.source.head}}, stored.Delivery().Roots())
	require.Equal(t, stored.Submitted().Commit(), got.Commit)
	require.Equal(t, stored.Delivery().Roots(), got.Roots)
	require.Equal(t, []string{"/home/me/repo", "/home/me/web"}, r.source.headAt, "each root's branch is read from its own repository")
}

func TestSubmit_ATaskOfTwoRootsWithNothingCommittedInEitherIsRefused(t *testing.T) {
	r := newRig(t)
	started := r.startedOnTwoRoots(t)
	unchanged, _ := domain.ParseSubject(started.Pin().Base("").String(), treeB)
	r.source.head = unchanged

	_, err := r.svc.Submit(t.Context(), started.Run(), checklist(), domain.ReviewChoiceInput{}, domain.ConsultInput{})

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "commit your work first")
	require.Equal(t, domain.TaskStateActive, r.stored(t, started.ID()).State())
}

func TestBuildPrompt_ATaskOfTwoRootsIsToldEachRootsFolderAndBranch(t *testing.T) {
	r := newRig(t)
	task := r.readyTask(t)

	one := work.BuildPrompt(task, r.project, nil, nil)
	two := work.BuildPrompt(task, twoRootProject(t, r.project), nil, nil)

	require.NotContains(t, one, "roots")
	require.Contains(t, two, "This project has 2 roots")
	require.Contains(t, two, "- web: /home/me/web/.scv/worktrees/"+taskUID+", branch "+task.Branch().String())
	require.NotContains(t, one, "starts with the root")
	require.Contains(t, two, "Each path starts with the root it is in, so web/src/** is src/** in the root web.")
}

func TestBuildPrompt_ATaskWithAFolderRootIsToldToKeepBackupsAndThatACommitInANestedRepositoryIsNotSeen(t *testing.T) {
	r := newRig(t)
	r.withNotesFolder(t, domain.FolderChanges{})
	project, err := r.store.GetProject(t.Context(), r.project.ID())
	require.NoError(t, err)

	prompt := work.BuildPrompt(r.readyTask(t), project, nil, nil)

	require.Contains(t, prompt, "copy it to $SCV_BACKUP")
	require.Contains(t, prompt, "A commit made inside a repository nested in a folder root is not seen as a change")
}
