package gitrepo_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/city"
)

func headHash(t *testing.T, dir string) domain.GitHash {
	t.Helper()
	hash, err := domain.ParseGitHash(gitIn(t, dir, "rev-parse", "HEAD"))
	require.NoError(t, err)
	return hash
}

func remove(t *testing.T, dir, name string) {
	t.Helper()
	require.NoError(t, os.Remove(filepath.Join(dir, name)))
}

func added(path string, size int64) city.Change {
	return city.Change{Path: path, Kind: domain.ChangeAdded, Size: size}
}

func modified(path string, size int64) city.Change {
	return city.Change{Path: path, Kind: domain.ChangeModified, Size: size}
}

func deleted(path string) city.Change {
	return city.Change{Path: path, Kind: domain.ChangeDeleted}
}

func indexTime(t *testing.T, dir string) int64 {
	t.Helper()
	info, err := os.Stat(filepath.Join(dir, ".git", "index"))
	require.NoError(t, err)
	return info.ModTime().UnixNano()
}

func touchUnchanged(t *testing.T, dir, name string) {
	t.Helper()
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(dir, name), later, later))
}

func TestUncommitted_IsTheBaseAgainstTheWorkingTreeWithSizesFromDisk(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, ".gitignore", "*.log\n")
	write(t, f.source, "old name.go", "package old\n")
	write(t, f.source, "bin", "a\x00b")
	commitAll(t, f.source, "setup")
	base := headHash(t, f.source)
	write(t, f.source, "src/x.go", "committed\n")
	commitAll(t, f.source, "work")
	write(t, f.source, "a_test.go", "dirty\n")
	write(t, f.source, "with space.go", "12345")
	write(t, f.source, "niño.go", "123")
	write(t, f.source, "new\nline.go", "1")
	write(t, f.source, "debug.log", "ignored")
	remove(t, f.source, "src/gone.go")
	gitIn(t, f.source, "mv", "old name.go", "new name.go")
	gitIn(t, f.source, "rm", "--quiet", "--cached", "project.json")
	touchUnchanged(t, f.source, "README.md")
	touchUnchanged(t, f.source, "bin")
	before := indexTime(t, f.source)

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, []city.Change{
		modified("a_test.go", 6),
		added("new\nline.go", 1),
		added("new name.go", 12),
		added("niño.go", 3),
		deleted("old name.go"),
		modified("project.json", 3),
		deleted("src/gone.go"),
		modified("src/x.go", 10),
		added("with space.go", 5),
	}, changes)
	require.Equal(t, before, indexTime(t, f.source), "a read for the city writes nothing in the checkout")
}

func TestUncommitted_LeavesOutLinksAndNestedRepositoriesAndCountsATypeChangeAndAConflictAsModified(t *testing.T) {
	f := newFixture(t)
	require.NoError(t, os.Symlink("README.md", filepath.Join(f.source, "link")))
	require.NoError(t, os.Symlink("README.md", filepath.Join(f.source, "becomes-file")))
	commitAll(t, f.source, "links")
	gitIn(t, f.source, "checkout", "--quiet", "-b", "other")
	write(t, f.source, "src/x.go", "theirs\n")
	commitAll(t, f.source, "theirs")
	gitIn(t, f.source, "checkout", "--quiet", "main")
	write(t, f.source, "src/x.go", "ours\n")
	commitAll(t, f.source, "ours")
	base := headHash(t, f.source)
	merge := gittest.Command(t.Context(), "merge", "other")
	merge.Dir = f.source
	require.Error(t, merge.Run())
	write(t, f.source, "src/x.go", "both\n")
	remove(t, f.source, "link")
	remove(t, f.source, "becomes-file")
	write(t, f.source, "becomes-file", "now")
	require.NoError(t, os.Symlink("README.md", filepath.Join(f.source, "untracked-link")))
	nested := filepath.Join(f.source, "nested")
	require.NoError(t, os.MkdirAll(nested, 0o755))
	gitIn(t, nested, "init", "--quiet")

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, []city.Change{modified("becomes-file", 3), modified("src/x.go", 5)}, changes)
}

func TestCommitted_IsWhatChangedBetweenTwoCommitsWithTheSizesAtTheHead(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	write(t, f.source, "src/x.go", "1234567")
	write(t, f.source, "new\nline.go", "12")
	remove(t, f.source, "src/gone.go")
	require.NoError(t, os.Symlink("README.md", filepath.Join(f.source, "link")))
	gitIn(t, f.source, "update-index", "--add", "--cacheinfo", "160000,"+base.String()+",sub")
	gitIn(t, f.source, "add", "-A", "--", "src", "new\nline.go", "link")
	gitIn(t, f.source, "commit", "--quiet", "-m", "work")
	head := headHash(t, f.source)
	write(t, f.source, "src/x.go", "not committed, and longer than what was")

	changes, err := f.git.Committed(t.Context(), f.source, base, head)

	require.NoError(t, err)
	require.ElementsMatch(t, []city.Change{added("new\nline.go", 2), deleted("src/gone.go"), modified("src/x.go", 7)}, changes)
}

func TestDiffering_NamesWhatTheCheckoutChangedSinceTheBaseButNotUntrackedFiles(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	write(t, f.source, "src/x.go", "committed\n")
	commitAll(t, f.source, "work")
	write(t, f.source, "a_test.go", "dirty\n")
	remove(t, f.source, "src/gone.go")
	write(t, f.source, "untracked.go", "x")
	touchUnchanged(t, f.source, "README.md")
	before := indexTime(t, f.source)

	names, err := f.git.Differing(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, map[string]bool{"a_test.go": true, "src/gone.go": true, "src/x.go": true}, names)
	require.Equal(t, before, indexTime(t, f.source), "a read for the city writes nothing in the checkout")
}

func TestHeadOf_IsTheCommitTheCheckoutIsOn(t *testing.T) {
	f := newFixture(t)

	head, err := f.git.HeadOf(t.Context(), f.source)

	require.NoError(t, err)
	require.Equal(t, gitIn(t, f.source, "rev-parse", "HEAD"), head.String())
}

func TestCityReads_ACommitGitDoesNotHaveIsAnError(t *testing.T) {
	f := newFixture(t)
	missing, err := domain.ParseGitHash("0123456789012345678901234567890123456789")
	require.NoError(t, err)
	head := headHash(t, f.source)

	_, err = f.git.Uncommitted(t.Context(), f.source, missing)
	require.Error(t, err)
	_, err = f.git.Committed(t.Context(), f.source, missing, head)
	require.Error(t, err)
	_, err = f.git.Committed(t.Context(), f.source, head, missing)
	require.Error(t, err)
	_, err = f.git.Differing(t.Context(), f.source, missing)
	require.Error(t, err)
}

func TestUncommitted_ReportsWhatIsOnDiskWhenTheIndexOrAFolderSaysOtherwise(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	write(t, f.source, "staged.go", "x")
	gitIn(t, f.source, "add", "staged.go")
	remove(t, f.source, "staged.go")
	require.NoError(t, os.RemoveAll(filepath.Join(f.source, "src")))
	write(t, f.source, "src", "now a file")

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, []city.Change{added("src", 10), deleted("src/gone.go"), deleted("src/x.go")}, changes)
}
