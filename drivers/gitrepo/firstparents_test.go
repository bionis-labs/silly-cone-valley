package gitrepo_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestFirstParents_ListsTheGoalBranchFromItsTipWithParentsAndSubjectsDownToTheBase(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	merged := engineMerge(t, f, root, a, taskAUID, "Part A")
	verified := gitIn(t, a.Root, "rev-parse", "HEAD")
	tree := gitIn(t, root, "rev-parse", merged.Merged.Commit().String()+"^{tree}")
	planted := gitIn(t, root, "commit-tree", tree, "-p", merged.Merged.Commit().String(), "-m", "wip: on the goal branch\n\nwith a body")
	gitIn(t, root, "update-ref", "refs/heads/"+goal.Branch().String(), planted)

	chain, err := f.git.FirstParents(t.Context(), root, base, f.tip(t, root, goal).Commit())

	require.NoError(t, err)
	require.Len(t, chain, 2)
	require.Equal(t, planted, chain[0].Commit.String())
	require.Equal(t, []domain.GitHash{merged.Merged.Commit()}, chain[0].Parents)
	require.Equal(t, "wip: on the goal branch", chain[0].Subject)
	require.Equal(t, merged.Merged.Commit(), chain[1].Commit)
	require.Equal(t, []string{base.String(), verified}, []string{chain[1].Parents[0].String(), chain[1].Parents[1].String()})
	require.Equal(t, "Merge task "+taskAUID+": Part A", chain[1].Subject)
}

func TestFirstParents_AGoalBranchStillAtItsBaseHasNoCommits(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)

	chain, err := f.git.FirstParents(t.Context(), root, base, f.tip(t, root, goal).Commit())

	require.NoError(t, err)
	require.Empty(t, chain)
}
