package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func TestFolderDiff_ShowsEachChangedFileAgainstItsKeptCopyOrWholeAndNamesWhatItCannotShow(t *testing.T) {
	f := newFixture(t)
	folder, backup := t.TempDir(), t.TempDir()
	write(t, backup, "plan.md", "one\ntwo\n")
	write(t, folder, "plan.md", "one\nthree\n")
	write(t, folder, "new.md", "fresh\n")
	write(t, folder, "unkept.md", "now\n")
	write(t, backup, "old.md", "gone\n")
	write(t, folder, "big.txt", strings.Repeat("x", gitrepo.MaxFolderFileBytes+1))
	write(t, backup, "same.md", "same\n")
	write(t, folder, "same.md", "same\n")
	changes := domain.FolderChanges{Added: []string{"new.md"}, Changed: []string{"big.txt", "plan.md", "same.md", "unkept.md"}, Removed: []string{"old.md", "lost.md"}, Left: 2}

	diff, err := f.git.FolderDiff(t.Context(), folder, backup, changes)

	require.NoError(t, err)
	require.True(t, diff.Truncated, "changes past the listed ones are left out")
	require.Equal(t, []task.FileStat{
		{Path: "new.md", Kind: domain.ChangeAdded, InPlace: true}, {Path: "big.txt", Kind: domain.ChangeModified, InPlace: true}, {Path: "plan.md", Kind: domain.ChangeModified, InPlace: true},
		{Path: "same.md", Kind: domain.ChangeModified, InPlace: true}, {Path: "unkept.md", Kind: domain.ChangeModified, InPlace: true},
		{Path: "old.md", Kind: domain.ChangeDeleted, InPlace: true}, {Path: "lost.md", Kind: domain.ChangeDeleted, InPlace: true},
	}, diff.Files, "a folder's files carry no line counts, so each is marked in place")
	for _, want := range []string{
		"diff --git a/new.md b/new.md\nnew file mode 100644\n--- /dev/null\n+++ b/new.md\n@@ -0,0 +1 @@\n+fresh\n",
		"diff --git a/big.txt b/big.txt\nno copy was kept before the change, so this is the whole file as it is now\nover 1024 KiB, not shown\n",
		"diff --git a/plan.md b/plan.md\n--- a/plan.md\n+++ b/plan.md\n@@ -1,2 +1,2 @@\n one\n-two\n+three\n",
		"diff --git a/same.md b/same.md\nthe same content as the copy kept before the change (its time or mode changed)\n",
		"diff --git a/unkept.md b/unkept.md\nno copy was kept before the change, so this is the whole file as it is now\nnew file mode 100644\n--- /dev/null\n+++ b/unkept.md\n@@ -0,0 +1 @@\n+now\n",
		"diff --git a/old.md b/old.md\ndeleted file mode 100644\n--- a/old.md\n+++ /dev/null\n@@ -1 +0,0 @@\n-gone\n",
		"diff --git a/lost.md b/lost.md\nremoved, and no copy was kept before it was removed\n",
	} {
		require.Contains(t, diff.Text, want)
	}
	require.NotContains(t, diff.Text, folder)
	require.NotContains(t, diff.Text, backup)
}

func TestFolderLines_CountsTheLinesOfAFileInTheFolderAndRefusesWhatIsNotOne(t *testing.T) {
	f := newFixture(t)
	folder := t.TempDir()
	write(t, folder, "notes/three.md", "a\nb\nc\n")
	require.NoError(t, os.Symlink("notes/three.md", filepath.Join(folder, "link.md")))

	got, err := f.git.FolderLines(t.Context(), folder, "notes/three.md")

	require.NoError(t, err)
	require.Equal(t, 3, got)
	for _, name := range []string{"notes", "missing.md", "link.md", "../outside", "/etc/passwd"} {
		_, err := f.git.FolderLines(t.Context(), folder, name)
		require.Error(t, err, name)
	}
}
