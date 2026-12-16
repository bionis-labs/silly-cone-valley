package e2e_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

type projectStore interface {
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	GetGoal(ctx context.Context, id domain.GoalID) (domain.Goal, error)
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
}

func repositoryOfGoal(t *testing.T, s projectStore, id domain.GoalID) string {
	t.Helper()
	goal, err := s.GetGoal(t.Context(), id)
	require.NoError(t, err)
	project, err := s.GetProject(t.Context(), goal.ProjectID())
	require.NoError(t, err)
	return project.Home().Repository().String()
}

func repositoryOfTask(t *testing.T, s projectStore, id domain.TaskID) domain.Repository {
	t.Helper()
	current, err := s.GetTask(t.Context(), id)
	require.NoError(t, err)
	project, err := s.GetProject(t.Context(), current.ProjectID())
	require.NoError(t, err)
	return project.Home().Repository()
}

func worktreeOfTask(t *testing.T, s projectStore, id domain.TaskID) string {
	t.Helper()
	return repositoryOfTask(t, s, id).TaskWorktree(id)
}

func worktreeIn(repository, taskID string) string {
	return filepath.Join(repository, domain.WorkFolder, "worktrees", taskID)
}

func awaitRefs(t *testing.T, repository, want, why string) {
	t.Helper()
	eventually.Until(t, func() bool { return shell(t, repository, "git", "for-each-ref") == want }, 30*time.Second, 50*time.Millisecond, "%s: want\n%s\ngot\n%s", why, want, shell(t, repository, "git", "for-each-ref"))
}
