package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type copying struct {
	git  *gitrepo.Git
	root string
	tip  domain.GitHash
	dir  string
}

func newCopying(t *testing.T) copying {
	t.Helper()
	f := newFixture(t)
	builder := f.prepare(t)
	write(t, builder.Root, "src/api.go", "package api\nvar tip = 1\n")
	write(t, builder.Root, "src/b.go", "package b\n")
	write(t, builder.Root, "docs/readme.md", "# goal\n")
	write(t, builder.Root, "src/huge.bin", strings.Repeat("x", 70<<10))
	for i := range 7 {
		write(t, builder.Root, "many/f"+string(rune('a'+i))+".go", "package many\n")
	}
	require.NoError(t, os.Symlink("api.go", filepath.Join(builder.Root, "src/link.go")))
	commitAll(t, builder.Root, "the goal tip")
	tip, err := domain.ParseGitHash(gitIn(t, builder.Root, "rev-parse", "HEAD"))
	require.NoError(t, err)
	dir, err := f.git.Look(t.Context(), f.repository(t), "room-a-1", f.mainBase(t))
	require.NoError(t, err)
	return copying{git: f.git, root: f.source, tip: tip, dir: dir}
}

func TestCopyFromGoal_PutsTheNamedFilesAtTheGoalTipUnderOtherInsideTheWorktree(t *testing.T) {
	c := newCopying(t)

	copied, err := c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"src/api.go", "docs/readme.md", "src/missing.go"}, c.dir)

	require.NoError(t, err)
	require.Equal(t, []string{"src/api.go", "docs/readme.md"}, copied)
	got, err := os.ReadFile(filepath.Join(c.dir, "other", "src", "api.go"))
	require.NoError(t, err)
	require.Equal(t, "package api\nvar tip = 1\n", string(got))
	readme, err := os.ReadFile(filepath.Join(c.dir, "other", "docs", "readme.md"))
	require.NoError(t, err)
	require.Equal(t, "# goal\n", string(readme))
	require.NoFileExists(t, filepath.Join(c.dir, "other", "src", "missing.go"))
}

func TestCopyFromGoal_CopiesRegularFilesOnlyAndNeverALinkOrAFolderOrABigFile(t *testing.T) {
	c := newCopying(t)

	copied, err := c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"src/link.go", "src", "src/huge.bin", "src/b.go"}, c.dir)

	require.NoError(t, err)
	require.Equal(t, []string{"src/b.go"}, copied)
	require.NoFileExists(t, filepath.Join(c.dir, "other", "src", "link.go"))
	require.NoFileExists(t, filepath.Join(c.dir, "other", "src", "huge.bin"))
	entries, err := os.ReadDir(filepath.Join(c.dir, "other", "src"))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestCopyFromGoal_RefusesPathsThatEscapeAndAnythingButAnEngineWorktree(t *testing.T) {
	c := newCopying(t)

	copied, err := c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"../x", "/etc/passwd", "src/../../x", ".git/config", "src/b.go"}, c.dir)
	require.NoError(t, err)
	require.Equal(t, []string{"src/b.go"}, copied)

	_, err = c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"src/b.go"}, t.TempDir())
	require.ErrorContains(t, err, "is not a worktree of the engine")
	_, err = c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"src/b.go"}, filepath.Join(filepath.Dir(c.dir), "room-missing-1"))
	require.Error(t, err)
}

func TestCopyFromGoal_CopiesAtMostTheFirstFiveFilesAndRefusesToWriteIntoAFolderNamedOtherThatTheWorktreeHas(t *testing.T) {
	c := newCopying(t)
	var many []string
	for i := range 7 {
		many = append(many, "many/f"+string(rune('a'+i))+".go")
	}

	copied, err := c.git.CopyFromGoal(t.Context(), c.root, c.tip, many, c.dir)

	require.NoError(t, err)
	require.Equal(t, many[:5], copied)
	require.NoFileExists(t, filepath.Join(c.dir, "other", "many", "ff.go"))

	taken := newCopying(t)
	require.NoError(t, os.MkdirAll(filepath.Join(taken.dir, "other"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(taken.dir, "other", "mine.go"), []byte("x"), 0o644))
	_, err = taken.git.CopyFromGoal(t.Context(), taken.root, taken.tip, []string{"src/b.go"}, taken.dir)
	require.ErrorIs(t, err, room.ErrOtherFolderTaken)
	require.NoFileExists(t, filepath.Join(taken.dir, "other", "src", "b.go"))
}

func TestCopyFromGoal_ACommitThatIsNotThereIsAnError(t *testing.T) {
	c := newCopying(t)

	_, err := c.git.CopyFromGoal(t.Context(), c.root, mustHash(t, strings.Repeat("ab", 20)), []string{"src/b.go"}, c.dir)

	require.Error(t, err)
}

func TestCopyFromGoal_AGlobOrAFolderNamesNothingAndOnlyTheNamedPathsAreLookedUp(t *testing.T) {
	c := newCopying(t)

	copied, err := c.git.CopyFromGoal(t.Context(), c.root, c.tip, []string{"src/*.go", "src/?.go", "docs", "many"}, c.dir)

	require.NoError(t, err)
	require.Empty(t, copied)
	require.NoDirExists(t, filepath.Join(c.dir, "other"))
}
