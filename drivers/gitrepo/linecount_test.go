package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLineCount_CountsLinesOfARegularFileOfTheCommitAndRefusesEverythingElse(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/three.go", "a\nb\nc\n")
	write(t, wt.Root, "src/unterminated.go", "a\nb")
	write(t, wt.Root, "src/empty.go", "")
	require.NoError(t, os.Symlink("src/three.go", filepath.Join(wt.Root, "inside.txt")))
	commitAll(t, wt.Root, "files")
	commit := head(t, f, wt).Commit()

	for name, want := range map[string]int{"src/three.go": 3, "src/unterminated.go": 2, "src/empty.go": 0} {
		got, err := f.git.LineCount(t.Context(), wt.Root, commit, name)
		require.NoError(t, err, name)
		require.Equal(t, want, got, name)
	}
	for _, name := range []string{"src", "missing.go", "inside.txt", "../outside", "/etc/passwd", "src/../../x"} {
		_, err := f.git.LineCount(t.Context(), wt.Root, commit, name)
		require.Error(t, err, name)
	}
}

func TestLineCount_ReadsTheCommitAndNeverTheWorkingTree(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/three.go", "a\nb\nc\n")
	commitAll(t, wt.Root, "three lines")
	commit := head(t, f, wt).Commit()
	write(t, wt.Root, "src/three.go", "only one\n")
	write(t, wt.Root, "src/untracked.go", "x\n")

	got, err := f.git.LineCount(t.Context(), wt.Root, commit, "src/three.go")
	require.NoError(t, err)
	_, untrackedErr := f.git.LineCount(t.Context(), wt.Root, commit, "src/untracked.go")

	require.Equal(t, 3, got)
	require.Error(t, untrackedErr, "a file the commit does not hold is not there")
}
