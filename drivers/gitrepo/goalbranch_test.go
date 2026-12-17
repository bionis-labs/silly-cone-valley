package gitrepo_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func branchExists(t *testing.T, root string, branch domain.Branch) bool {
	t.Helper()
	return gitIn(t, root, "for-each-ref", "--format=%(refname)", "refs/heads/"+branch.String()) != ""
}

func TestRetireGoalBranch_DeletesTheBranchAtTheMergedHeadOnceAndThenHasNothingToDo(t *testing.T) {
	f := newFixture(t)
	_, goal, base := f.integration(t)
	repository := f.request(t).Repository

	deleted, err := f.git.RetireGoalBranch(t.Context(), repository, goal.Branch(), base)
	require.NoError(t, err)
	require.True(t, deleted)
	require.False(t, branchExists(t, repository.String(), goal.Branch()))

	deleted, err = f.git.RetireGoalBranch(t.Context(), repository, goal.Branch(), base)
	require.NoError(t, err)
	require.False(t, deleted)
}

func TestRetireGoalBranch_ABranchTheOwnerAddedACommitToStays(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	repository := f.request(t).Repository
	owners := gitIn(t, root, "commit-tree", "-p", base.String(), "-m", "the owner's own commit", base.String()+"^{tree}")
	gitIn(t, root, "update-ref", "refs/heads/"+goal.Branch().String(), owners)

	deleted, err := f.git.RetireGoalBranch(t.Context(), repository, goal.Branch(), base)

	require.ErrorContains(t, err, "so it stays")
	require.False(t, deleted)
	require.Equal(t, owners, gitIn(t, root, "rev-parse", "refs/heads/"+goal.Branch().String()))
}

func TestRetireGoalBranch_ABranchCheckedOutInAnotherWorktreeStays(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	repository := f.request(t).Repository
	gitIn(t, root, "worktree", "add", "--quiet", filepath.Join(t.TempDir(), "owners"), goal.Branch().String())

	deleted, err := f.git.RetireGoalBranch(t.Context(), repository, goal.Branch(), base)

	require.ErrorContains(t, err, "is checked out in")
	require.False(t, deleted)
	require.True(t, branchExists(t, root, goal.Branch()))
}
