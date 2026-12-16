package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	worktreeTaskID = "0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01"
	worktreeGoalID = "7a1f6c52-1e0e-4b53-9a53-1d7d2f1c9e02"
)

func TestRepository_TheEnginesFoldersLiveInsideTheOwnersRepository(t *testing.T) {
	repo, err := domain.ParseRepository("/home/me/dev/app")
	require.NoError(t, err)
	task, err := domain.ParseTaskID(worktreeTaskID)
	require.NoError(t, err)
	goal, err := domain.ParseGoalID(worktreeGoalID)
	require.NoError(t, err)

	require.Equal(t, "/home/me/dev/app/.scv", repo.Work())
	require.Equal(t, "/home/me/dev/app/.scv/worktrees/"+worktreeTaskID, repo.TaskWorktree(task))
	require.Equal(t, "/home/me/dev/app/.scv/worktrees/goal-"+worktreeGoalID, repo.GoalWorktree(goal))
	require.Equal(t, "/home/me/dev/app/.scv/worktrees/review-t1-abc", repo.Look("review-t1-abc"))
	require.Equal(t, "/home/me/dev/app/.scv/shared", repo.Shared())
	require.Equal(t, "/home/me/dev/app/.scv/backup/"+worktreeTaskID, repo.Backup(task))
	require.Equal(t, "refs/scv/kept/"+worktreeTaskID, domain.KeptRef(task))
}

func TestIsEngineWorktree_IsTrueForAFolderDirectlyUnderScvWorktreesOnly(t *testing.T) {
	for dir, want := range map[string]bool{
		"/home/me/dev/app/.scv/worktrees/" + worktreeTaskID: true,
		"/home/me/dev/app/.scv/worktrees/review-t1-abc":     true,
		"/home/me/dev/app/.scv/worktrees":                   false,
		"/home/me/dev/app/.scv/worktrees/a/b":               false,
		"/home/me/dev/app/.scv/shared/x":                    false,
		"/home/me/dev/app/worktrees/x":                      false,
		"/home/me/dev/app/.scv/worktrees/.hidden":           false,
		"/home/me/dev/app/.scv/worktrees/../x":              false,
		"/home/me/dev/app/.scv/worktrees/x/":                false,
		".scv/worktrees/x":                                  false,
		"":                                                  false,
	} {
		require.Equal(t, want, domain.IsEngineWorktree(dir), dir)
	}
}

func TestWorktreeOwnerOf_NamesTheTaskOrTheGoalAFolderBelongsTo(t *testing.T) {
	require.Equal(t, domain.WorktreeOwner{Task: worktreeTaskID}, domain.WorktreeOwnerOf(worktreeTaskID))
	require.Equal(t, domain.WorktreeOwner{Goal: worktreeGoalID}, domain.WorktreeOwnerOf("goal-"+worktreeGoalID))
	require.Equal(t, domain.WorktreeOwner{}, domain.WorktreeOwnerOf("review-"+worktreeTaskID+"-abc"))
	require.Equal(t, domain.WorktreeOwner{}, domain.WorktreeOwnerOf("goal-nope"))
}
