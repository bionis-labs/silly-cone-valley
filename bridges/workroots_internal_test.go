package bridges

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (w *sourceWorld) addRoot(t *testing.T, name string) domain.Root {
	t.Helper()
	dir := filepath.Join(filepath.Dir(w.repo), name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	git(t, dir, "init", "--quiet", "--initial-branch=main")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "README.md"), []byte("web\n"), 0o644))
	git(t, dir, "add", ".")
	git(t, dir, "commit", "--quiet", "-m", "base")
	repository, err := domain.ParseRepository(dir)
	require.NoError(t, err)
	branch, _ := domain.ParseBranch("main")
	root := domain.NewRepositoryRoot(domain.RootIDOf(repository), repository, branch)
	w.project, _, err = w.project.AddRoot(root, domainTime())
	require.NoError(t, err)
	return root
}

func hashOf(t *testing.T, s string) domain.GitHash {
	t.Helper()
	h, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return h
}

func TestWorkSource_ATaskOfTwoRootsGetsAWorktreeInEachRepositoryAndPinsEachBase(t *testing.T) {
	w := newSourceWorld(t)
	web := w.addRoot(t, "web")
	webDir := web.Repository().String()

	prepared, err := w.source.Prepare(t.Context(), w.task, w.project, w.persona, domain.Goal{})
	require.NoError(t, err)

	home := w.project.Home()
	require.Equal(t, home.Repository().TaskWorktree(w.task.ID()), prepared.Root)
	require.Equal(t, []domain.RootCommit{{Root: home.ID(), Commit: hashOf(t, git(t, w.repo, "rev-parse", "main"))}, {Root: "web", Commit: hashOf(t, git(t, webDir, "rev-parse", "main"))}}, prepared.Pin.Bases())
	for _, root := range w.project.Roots() {
		require.Equal(t, w.task.Branch().String(), git(t, root.Repository().TaskWorktree(w.task.ID()), "rev-parse", "--abbrev-ref", "HEAD"))
	}
}

func TestWorkSource_AGoalTaskOfTwoRootsStartsAtEachRootsGoalBranch(t *testing.T) {
	w := newSourceWorld(t)
	web := w.addRoot(t, "web")
	webBase := hashOf(t, git(t, web.Repository().String(), "rev-parse", "main"))
	goal := w.goal(t)
	snap := goal.Snapshot()
	snap.RootBases = append(snap.RootBases, domain.RootCommit{Root: web.ID(), Commit: webBase})
	goal, err := domain.RestoreGoal(snap)
	require.NoError(t, err)

	prepared, err := w.source.Prepare(t.Context(), w.goalTask(t, goalTaskUID, goal), w.project, w.persona, goal)

	require.NoError(t, err)
	require.Equal(t, webBase, prepared.Pin.Base(web.ID()))
	require.Equal(t, webBase.String(), git(t, web.Repository().String(), "rev-parse", goal.Branch().String()), "the goal branch is opened in every root")
}
