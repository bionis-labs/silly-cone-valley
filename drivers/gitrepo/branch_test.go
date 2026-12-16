package gitrepo_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
)

var _ folders.Branches = (*gitrepo.Git)(nil)

func TestCurrentBranch_IsTheBranchCheckedOutInTheFolderAndEmptyWhenDetached(t *testing.T) {
	fx := newFixture(t)
	linked := filepath.Join(filepath.Dir(fx.source), "linked")
	gitIn(t, fx.source, "worktree", "add", "--quiet", "-b", "feature/picker", linked)

	home, err := fx.git.CurrentBranch(t.Context(), fx.source)
	require.NoError(t, err)
	worktree, err := fx.git.CurrentBranch(t.Context(), linked)
	require.NoError(t, err)
	gitIn(t, fx.source, "checkout", "--quiet", "--detach")
	detached, err := fx.git.CurrentBranch(t.Context(), fx.source)
	require.NoError(t, err)

	require.Equal(t, "main", home)
	require.Equal(t, "feature/picker", worktree)
	require.Empty(t, detached)
}
