package e2e_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func TestRootsWalk_ASecondRootIsKeptAcrossARestartAndCanBeRemovedUntilATaskStarts(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true)
	docs := filepath.Join(filepath.Dir(w.source), "docs")
	shell(t, filepath.Dir(w.source), "git", "init", "--quiet", "--initial-branch=trunk", docs)
	shell(t, docs, "git", "config", "user.name", "Owner")
	shell(t, docs, "git", "config", "user.email", "owner@example.com")
	writeFile(t, docs, "index.md", "docs\n")
	shell(t, docs, "git", "add", ".")
	shell(t, docs, "git", "commit", "--quiet", "-m", "base")

	added, err := w.b.Task.AddRoot(t.Context(), task.AddRootInput{ProjectID: w.project, Repository: docs, Branch: "trunk"})
	require.NoError(t, err)
	require.Equal(t, []string{"source", "docs"}, rootsOfView(added))
	w.restart(t)

	board, err := w.b.Task.Board(t.Context())
	require.NoError(t, err)
	roots := board.Projects[0].Roots
	require.Equal(t, []string{"source", "docs"}, rootsOfView(board.Projects[0]), "both roots are read back after a restart, home first")
	require.Equal(t, task.RootView{ID: "source", Kind: "repository", Path: w.source, Branch: "main"}, roots[0])
	require.Equal(t, task.RootView{ID: "docs", Kind: "repository", Path: docs, Branch: "trunk"}, roots[1])

	_, err = w.b.Task.RemoveRoot(t.Context(), task.RootInput{ProjectID: w.project, Root: "source"})
	require.ErrorContains(t, err, "home root")
	removed, err := w.b.Task.RemoveRoot(t.Context(), task.RootInput{ProjectID: w.project, Root: "docs"})
	require.NoError(t, err)
	require.Equal(t, []string{"source"}, rootsOfView(removed))
	w.start(t)
	_, err = w.b.Task.AddRoot(t.Context(), task.AddRootInput{ProjectID: w.project, Repository: docs, Branch: "trunk"})
	require.ErrorContains(t, err, "started under the current roots", "a task that started on one root keeps the project's roots as they were")
}

func TestRootsWalk_RemovingARootClearsTheFolderAndBranchAStartLeftInItsRepository(t *testing.T) {
	t.Parallel()
	w := newTaskWorldOn(t, true)
	docs := filepath.Join(filepath.Dir(w.source), "docs")
	shell(t, filepath.Dir(w.source), "git", "init", "--quiet", "--initial-branch=trunk", docs)
	shell(t, docs, "git", "config", "user.name", "Owner")
	shell(t, docs, "git", "config", "user.email", "owner@example.com")
	writeFile(t, docs, "index.md", "docs\n")
	shell(t, docs, "git", "add", ".")
	shell(t, docs, "git", "commit", "--quiet", "-m", "base")
	_, err := w.b.Task.AddRoot(t.Context(), task.AddRootInput{ProjectID: w.project, Repository: docs, Branch: "trunk"})
	require.NoError(t, err)
	repository, err := domain.ParseRepository(docs)
	require.NoError(t, err)
	id := domain.TaskID(w.task.ID)
	left := repository.TaskWorktree(id)
	shell(t, docs, "git", "worktree", "add", "--quiet", "-b", id.Branch().String(), left)
	require.DirExists(t, left)

	_, err = w.b.Task.RemoveRoot(t.Context(), task.RootInput{ProjectID: w.project, Root: "docs"})

	require.NoError(t, err)
	require.NoDirExists(t, left, "the folder of a task that never started is gone with the root")
	require.Empty(t, strings.TrimSpace(shell(t, docs, "git", "branch", "--list", id.Branch().String())), "and so is its branch")
}

func rootsOfView(p task.ProjectView) []string {
	var out []string
	for _, r := range p.Roots {
		out = append(out, r.ID)
	}
	return out
}
