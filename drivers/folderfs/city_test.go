package folderfs_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderfs"
)

func put(t *testing.T, root, name, text string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(text), 0o644))
}

func TestWalk_ListsRegularFilesMarksRecentOnesAndSkipsHiddenAndVendored(t *testing.T) {
	root := t.TempDir()
	put(t, root, "notes/a.md", "hello")
	put(t, root, "notes/old.md", "old")
	put(t, root, "node_modules/x.js", "x")
	put(t, root, ".git/config", "x")
	old := time.Now().Add(-200 * 24 * time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(root, "notes/old.md"), old, old))

	scan, err := folderfs.New().Walk(t.Context(), root, 90*24*time.Hour, 100)

	require.NoError(t, err)
	got := map[string]int{}
	for _, file := range scan.Files {
		got[file.Path] = file.Churn
	}
	require.Equal(t, map[string]int{"notes/a.md": 1, "notes/old.md": 0}, got)
}

func TestWalk_StopsAtTheLimit(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		put(t, root, name, "x")
	}

	scan, err := folderfs.New().Walk(t.Context(), root, time.Hour, 2)

	require.NoError(t, err)
	require.Len(t, scan.Files, 2)
	require.True(t, scan.Truncated)
}

func TestRead_ReturnsAFileInsideTheRootAndRefusesWhatLeavesItOrIsNotAPlainFile(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	put(t, root, "a/b.txt", "hello")
	put(t, outside, "secret.txt", "secret")
	require.NoError(t, os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "dir"), 0o700))

	got, err := folderfs.New().Read(t.Context(), root, "a/b.txt", 100)
	require.NoError(t, err)
	require.Equal(t, "hello", string(got.Data))

	for _, name := range []string{"link.txt", "../x", "dir", "missing"} {
		_, err := folderfs.New().Read(t.Context(), root, name, 100)
		require.ErrorIs(t, err, fs.ErrNotExist, name)
	}
	_, err = folderfs.New().Read(t.Context(), root, "a/b.txt", 3)
	require.ErrorIs(t, err, domain.ErrInvalid)
}
