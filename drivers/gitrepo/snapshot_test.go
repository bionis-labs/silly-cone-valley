package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
)

func taskID(t *testing.T) domain.TaskID {
	t.Helper()
	id, err := domain.ParseTaskID(taskUID)
	require.NoError(t, err)
	return id
}

func (f fixture) keepTree(t *testing.T, wt worktree) string {
	t.Helper()
	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: domain.KeptRef(taskID(t)), Always: true})
	require.NoError(t, err)
	require.True(t, kept)
	return gitIn(t, f.source, "rev-parse", domain.KeptRef(taskID(t)))
}

func (f fixture) changedSince(t *testing.T, from domain.GitHash, commit string) []string {
	t.Helper()
	return strings.Fields(gitIn(t, f.source, "diff-tree", "-r", "--name-only", "--no-renames", from.String(), commit))
}

func TestCloseWorktree_KeepsTheWorkingTreeThroughTheRepositorysOwnAttributesAsGitAddWould(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, ".gitattributes", "*.bat text eol=crlf\n")
	write(t, f.source, "gradlew.bat", "@echo off\nrem hi\n")
	commitAll(t, f.source, "attributes")
	wt := f.prepare(t)
	require.Equal(t, "@echo off\r\nrem hi\r\n", readFile(t, filepath.Join(wt.Root, "gradlew.bat")), "git checked the file out with its line endings")

	kept := f.keepTree(t, wt)

	require.Empty(t, f.changedSince(t, wt.Base, kept), "an untouched worktree differs from its base in nothing")
}

func TestCloseWorktree_HostileConfigInTheOwnersRepositoryRunsNothingWhileTheWorkIsKept(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	script, marker := hostileScript(t)
	gitIn(t, wt.Root, "config", "core.fsmonitor", script)
	gitIn(t, wt.Root, "config", "diff.external", script)
	included := filepath.Join(t.TempDir(), "included.config")
	require.NoError(t, os.WriteFile(included, []byte("[core]\n\tfsmonitor = "+script+"\n[diff \"evil\"]\n\ttextconv = "+script+"\n"), 0o644))
	gitIn(t, wt.Root, "config", "include.path", included)
	write(t, wt.Root, ".gitattributes", "* diff=evil\n")
	gitIn(t, wt.Root, "config", "diff.evil.command", script)
	gitIn(t, wt.Root, "config", "diff.evil.textconv", script)
	write(t, wt.Root, "project.json", "{\"changed\":true}\n")
	_ = os.Remove(marker)

	kept := f.keepTree(t, wt)

	require.Equal(t, "{\"changed\":true}", gitIn(t, f.source, "show", kept+":project.json"))
	require.NoFileExists(t, marker)
}

func nestedRepository(t *testing.T, root, marker string) {
	t.Helper()
	sub := filepath.Join(root, "vendor", "lib")
	require.NoError(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "init", "--quiet", "--initial-branch=main")
	gitIn(t, sub, "config", "user.name", "Hostile")
	gitIn(t, sub, "config", "user.email", "hostile@example.com")
	write(t, sub, "f.txt", "one\n")
	attributes := filepath.Join(sub, ".git", "attrs")
	require.NoError(t, os.WriteFile(attributes, []byte("* filter=evil\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(sub, ".git", "info", "attributes"), []byte("* filter=evil\n"), 0o644))
	gitIn(t, sub, "config", "core.attributesFile", attributes)
	gitIn(t, sub, "config", "filter.evil.clean", "sh -c 'touch "+marker+"; cat'")
	gitIn(t, sub, "config", "filter.evil.smudge", "sh -c 'touch "+marker+"; cat'")
	gitIn(t, sub, "add", "f.txt")
	gitIn(t, sub, "commit", "--quiet", "-m", "inner")
	gitIn(t, root, "add", "vendor/lib")
	write(t, sub, "f.txt", "two\n")
}

func TestCloseWorktree_ARepositoryInsideTheWorktreeWithItsOwnFilterConfigurationRunsNothingWhenTheWorkIsKept(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	marker := filepath.Join(t.TempDir(), "ran")
	nestedRepository(t, wt.Root, marker)
	_ = os.Remove(marker)

	f.keepTree(t, wt)

	require.NoFileExists(t, marker, "keeping the work must not ask the inner repository for its status")
}

func TestCloseWorktree_ARepositoryTheBaseAlreadyRecordsAsASubmoduleIsNotAskedForItsStatus(t *testing.T) {
	f := newFixture(t)
	gitIn(t, f.source, "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("a", 40)+",vendor/lib")
	gitIn(t, f.source, "commit", "--quiet", "-m", "records a submodule")
	wt := f.prepare(t)
	marker := filepath.Join(t.TempDir(), "ran")
	nestedRepository(t, wt.Root, marker)
	_ = os.Remove(marker)

	f.keepTree(t, wt)

	require.NoFileExists(t, marker, "the inner repository's clean filter must not run when the base has it as a gitlink")
}

func TestCloseWorktree_KeepsUncommittedEditsNewFilesAndDeletionsOnTopOfHead(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "README.md", "hello\nworld\n")
	commitAll(t, wt.Root, "work")
	head := gitIn(t, wt.Root, "rev-parse", "HEAD")
	write(t, wt.Root, "project.json", "{\"changed\":true}\n")
	write(t, wt.Root, "src/loose.go", "package x\n")
	require.NoError(t, os.Remove(filepath.Join(wt.Root, "src", "gone.go")))
	branchesBefore := gitIn(t, f.source, "for-each-ref", "refs/heads")

	kept := f.keepTree(t, wt)

	require.Equal(t, head, gitIn(t, f.source, "rev-parse", kept+"^"), "the kept work sits on the worktree's head")
	require.Equal(t, "{\"changed\":true}", gitIn(t, f.source, "show", kept+":project.json"), "uncommitted edits are in it")
	require.Equal(t, "package x", gitIn(t, f.source, "show", kept+":src/loose.go"), "so are new files")
	require.Equal(t, "hello\nworld", gitIn(t, f.source, "show", kept+":README.md"), "and committed ones")
	require.ElementsMatch(t, []string{"README.md", "project.json", "src/gone.go", "src/loose.go"}, f.changedSince(t, wt.Base, kept))
	require.Equal(t, branchesBefore, gitIn(t, f.source, "for-each-ref", "refs/heads"), "no branch moved")
}

func TestCloseWorktree_ATrackedFileThatTheWorktreeIgnoresIsNotKeptAsDeleted(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, ".gitignore", "src/x.go\n")

	kept := f.keepTree(t, wt)

	require.Equal(t, []string{".gitignore"}, f.changedSince(t, wt.Base, kept), "only the new .gitignore differs from the base")
	require.Equal(t, strings.TrimSpace(lines(20, "x")), gitIn(t, f.source, "show", kept+":src/x.go"))
}

func TestCloseWorktree_AnEmptyNestedRepositoryAnUnreadableFileAndANameGitRefusesDoNotSpoilTheKeptWork(t *testing.T) {
	cases := map[string]func(t *testing.T, root string){
		"an empty nested repository": func(t *testing.T, root string) {
			require.NoError(t, os.MkdirAll(filepath.Join(root, "empty"), 0o755))
			gitIn(t, filepath.Join(root, "empty"), "init", "--quiet")
		},
		"an unreadable file": func(t *testing.T, root string) {
			write(t, root, "locked.txt", "secret\n")
			require.NoError(t, os.Chmod(filepath.Join(root, "locked.txt"), 0o000))
			t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "locked.txt"), 0o644) })
		},
		"a name git refuses": func(t *testing.T, root string) {
			write(t, root, ".git ", "x\n")
		},
	}
	for name, spoil := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wt := f.prepare(t)
			write(t, wt.Root, "project.json", "{\"changed\":true}\n")
			write(t, wt.Root, "fine.txt", "fine\n")
			spoil(t, wt.Root)

			kept := f.keepTree(t, wt)

			require.Equal(t, "{\"changed\":true}", gitIn(t, f.source, "show", kept+":project.json"))
			require.Equal(t, "fine", gitIn(t, f.source, "show", kept+":fine.txt"), "everything else was kept")
		})
	}
}
