package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWorkingDiff_ShowsCommittedEditedAndNewFilesAndLeavesTheFolderAsItWas(t *testing.T) {
	f := newFixture(t)
	w := f.prepare(t)
	write(t, w.Root, "README.md", "hello\nworld\n")
	commitAll(t, w.Root, "first")
	write(t, w.Root, "src/x.go", lines(20, "y"))
	write(t, w.Root, "fresh.txt", "brand new\n")
	before := gitIn(t, w.Root, "status", "--porcelain")

	text, err := f.git.WorkingDiff(t.Context(), w.Root, w.Base)

	require.NoError(t, err)
	require.Contains(t, text, "+world")
	require.Contains(t, text, "+y")
	require.Contains(t, text, "+++ b/fresh.txt")
	require.Contains(t, text, "+brand new")
	require.Equal(t, before, gitIn(t, w.Root, "status", "--porcelain"), "reading changes nothing")
}

func TestWorkingDiff_AFolderThatIsNotThereIsNoChanges(t *testing.T) {
	f := newFixture(t)
	text, err := f.git.WorkingDiff(t.Context(), filepath.Join(os.TempDir(), "scv-no-such-worktree"), f.mainBase(t))
	require.NoError(t, err)
	require.Empty(t, text)
}
