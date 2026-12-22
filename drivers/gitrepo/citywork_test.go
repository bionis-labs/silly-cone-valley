package gitrepo_test

import (
	"context"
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

func rewrite(t *testing.T, dir, name string) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), content, 0o644))
	touchUnchanged(t, dir, name)
}

func TestUncommitted_FilesThatTheOwnersAttributesConvertAreNotChangedWhenNobodyChangedThem(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "config", "filter.shout.clean", "tr a-z A-Z")
	gitIn(t, f.source, "config", "filter.shout.smudge", "tr A-Z a-z")
	write(t, f.source, ".gitattributes", "*.bat text eol=crlf\n*.up filter=shout\n")
	write(t, f.source, "run.bat", "one\ntwo\n")
	write(t, f.source, "note.up", "quiet\n")
	commitAll(t, f.source, "attributes")
	base := headHash(t, f.source)
	worktree := filepath.Join(t.TempDir(), "worktree")
	gitIn(t, f.source, "worktree", "add", "--quiet", "--detach", worktree)

	fresh, err := f.git.Uncommitted(t.Context(), worktree, base)
	require.NoError(t, err)
	require.Empty(t, fresh)

	rewrite(t, worktree, "run.bat")
	rewrite(t, worktree, "note.up")
	again, err := f.git.Uncommitted(t.Context(), worktree, base)
	require.NoError(t, err)
	require.Empty(t, again)
}

func TestUncommitted_ARenameThatOnlyChangesTheCaseIsOneDeletedAndOneAdded(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	gitIn(t, f.source, "mv", "README.md", "readme.md")

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, []city.Change{deleted("README.md"), added("readme.md", 6)}, changes)
}

func TestUncommitted_AFolderReplacedByALinkOutOfTheRepositoryGivesItsFilesAsDeleted(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	outside := t.TempDir()
	write(t, outside, "x.go", "elsewhere")
	write(t, outside, "gone.go", "elsewhere")
	require.NoError(t, os.RemoveAll(filepath.Join(f.source, "src")))
	require.NoError(t, os.Symlink(outside, filepath.Join(f.source, "src")))

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)

	require.NoError(t, err)
	require.Equal(t, []city.Change{deleted("src/gone.go"), deleted("src/x.go")}, changes)
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestCityReads_ASplitIndexGetsNoNewFileInTheOwnersGitFolder(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "config", "core.splitIndex", "true")
	gitIn(t, f.source, "config", "splitIndex.maxPercentChange", "0")
	gitIn(t, f.source, "update-index", "--split-index")
	base := headHash(t, f.source)
	write(t, f.source, "src/x.go", "edited\n")
	touchUnchanged(t, f.source, "README.md")
	before := namesIn(t, filepath.Join(f.source, ".git"))

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{modified("src/x.go", 7)}, changes)

	require.Equal(t, before, namesIn(t, filepath.Join(f.source, ".git")))
}

func TestCityReads_PathsAreRelativeToTheFolderReadAndNothingOutsideItIsListed(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "config", "diff.relative", "false")
	base := headHash(t, f.source)
	folder := filepath.Join(f.source, "src")
	write(t, folder, "x.go", "edited\n")
	write(t, folder, "added.go", "12")
	gitIn(t, folder, "add", "added.go")
	write(t, folder, "untracked.go", "123")
	remove(t, folder, "gone.go")
	write(t, f.source, "README.md", "outside\n")

	uncommitted, err := f.git.Uncommitted(t.Context(), folder, base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{added("added.go", 2), deleted("gone.go"), added("untracked.go", 3), modified("x.go", 7)}, uncommitted)

	commitAll(t, f.source, "work")
	committed, err := f.git.Committed(t.Context(), folder, base, headHash(t, f.source))
	require.NoError(t, err)
	require.ElementsMatch(t, []city.Change{added("added.go", 2), deleted("gone.go"), added("untracked.go", 3), modified("x.go", 7)}, committed)
}

func TestCityReads_TwoNamesThatReadTheSameAreOneEntry(t *testing.T) {
	f := newFixture(t)
	before := headHash(t, f.source)
	blob := gitIn(t, f.source, "rev-parse", "HEAD:README.md")
	for _, name := range []string{"a\xfe.go", "a\xff.go"} {
		gitIn(t, f.source, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+name)
	}
	gitIn(t, f.source, "commit", "--quiet", "-m", "odd names")
	base := headHash(t, f.source)

	committed, err := f.git.Committed(t.Context(), f.source, before, base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{added("a\ufffd.go", 6)}, committed)
	uncommitted, err := f.git.Uncommitted(t.Context(), f.source, base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{deleted("a\ufffd.go")}, uncommitted)
}

func TestCityReads_ACheckoutWithNoIndexIsReadAsAnEmptyIndex(t *testing.T) {
	f := newFixture(t)
	base := headHash(t, f.source)
	remove(t, f.source, ".git/index")
	remove(t, f.source, "src/gone.go")

	changes, err := f.git.Uncommitted(t.Context(), f.source, base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{modified("README.md", 6), modified("a_test.go", 44), modified("project.json", 3), deleted("src/gone.go"), modified("src/x.go", 97)}, changes)
	require.NoFileExists(t, filepath.Join(f.source, ".git", "index"))
}

func TestWithin_IsThePlaceOfTheFolderInItsRepositoryAndAWorktreeHoldsItThere(t *testing.T) {
	f := newFixture(t)
	folder := filepath.Join(f.source, "src")

	top, err := f.git.Within(t.Context(), f.source)
	require.NoError(t, err)
	require.Empty(t, top)
	within, err := f.git.Within(t.Context(), folder)
	require.NoError(t, err)
	require.Equal(t, "src/", within)

	base := headHash(t, f.source)
	worktree := filepath.Join(folder, ".scv", "worktrees", "one")
	gitIn(t, f.source, "worktree", "add", "--quiet", "--detach", worktree)
	write(t, filepath.Join(worktree, within), "x.go", "edited\n")
	changes, err := f.git.Uncommitted(t.Context(), filepath.Join(worktree, within), base)
	require.NoError(t, err)
	require.Equal(t, []city.Change{modified("x.go", 7)}, changes)
}

func TestUncommitted_AFilterThatKeepsTheOutputOpenDoesNotHoldTheReadPastItsTime(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "config", "filter.slow.clean", "sleep 8; cat")
	write(t, f.source, ".gitattributes", "*.slow filter=slow\n")
	write(t, f.source, "a.slow", "one\n")
	gitIn(t, f.source, "-c", "filter.slow.clean=cat", "add", "-A")
	gitIn(t, f.source, "commit", "--quiet", "-m", "slow")
	base := headHash(t, f.source)
	rewrite(t, f.source, "a.slow")
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	started := time.Now()

	_, err := f.git.Uncommitted(ctx, f.source, base)

	require.Error(t, err)
	require.Less(t, time.Since(started), 4*time.Second)
}

func TestUncommitted_ABaseThatMovedOnGivesOnlyTheWorktreesOwnFiles(t *testing.T) {
	f := newFixture(t)
	worktree := filepath.Join(t.TempDir(), "worktree")
	gitIn(t, f.source, "worktree", "add", "--quiet", "-b", "task", worktree)
	write(t, f.source, "theirs.go", "theirs\n")
	write(t, f.source, "src/x.go", "changed by them\n")
	remove(t, f.source, "src/gone.go")
	commitAll(t, f.source, "their work")
	tip := headHash(t, f.source)
	write(t, worktree, "README.md", "mine\n")
	write(t, worktree, "mine.go", "12")

	own := []city.Change{modified("README.md", 5), added("mine.go", 2)}
	changes, err := f.git.Uncommitted(t.Context(), worktree, tip)
	require.NoError(t, err)
	require.Equal(t, own, changes)

	commitAll(t, worktree, "my work")
	gitIn(t, worktree, "merge", "--quiet", "--no-edit", tip.String())
	changes, err = f.git.Uncommitted(t.Context(), worktree, tip)
	require.NoError(t, err)
	require.Equal(t, own, changes)
}
