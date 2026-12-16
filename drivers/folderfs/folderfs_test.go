package folderfs_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/folderfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/folders"
)

var _ folders.Disk = folderfs.Disk{}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	path := filepath.Join(parts...)
	require.NoError(t, os.MkdirAll(path, 0o755))
	return path
}

func TestFolders_ListsOnlyRealFoldersByNameAndNeverALinkOrAFile(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	mkdir(t, top, "code")
	mkdir(t, top, ".config")
	elsewhere := mkdir(t, t.TempDir(), "outside")
	require.NoError(t, os.Symlink(elsewhere, filepath.Join(top, "linked")))
	require.NoError(t, os.WriteFile(filepath.Join(top, "notes.txt"), []byte("x"), 0o600))

	names, err := folderfs.New().Folders(t.Context(), top)

	require.NoError(t, err)
	slices.Sort(names)
	require.Equal(t, []string{".config", "code"}, names)
}

func TestFolders_TranslatesWhatTheDiskSaysIntoTheUseCasesReasons(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	file := filepath.Join(top, "notes.txt")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	tests := []struct {
		name string
		path string
		want error
	}{
		{name: "says a missing path has no folder", path: filepath.Join(top, "gone"), want: folders.ErrNoFolder},
		{name: "says a path through a file has no folder", path: filepath.Join(file, "inside"), want: folders.ErrNoFolder},
		{name: "says a file is not a folder", path: file, want: folders.ErrNotFolder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := folderfs.New().Folders(t.Context(), tt.path)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestFolders_AFolderTheSystemKeepsClosedIsNoAccess(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	t.Parallel()
	closed := mkdir(t, t.TempDir(), "closed")
	require.NoError(t, os.Chmod(closed, 0))
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })

	_, err := folderfs.New().Folders(t.Context(), closed)

	require.ErrorIs(t, err, folders.ErrNoAccess)
}

func TestIsRepository_IsTrueForAGitFolderOrAGitFileAndFalseOtherwise(t *testing.T) {
	t.Parallel()
	top := t.TempDir()
	repo := mkdir(t, top, "repo")
	mkdir(t, repo, ".git")
	worktree := mkdir(t, top, "worktree")
	require.NoError(t, os.WriteFile(filepath.Join(worktree, ".git"), []byte("gitdir: /elsewhere\n"), 0o600))
	plain := mkdir(t, top, "plain")
	inside := mkdir(t, repo, "src")
	disk := folderfs.New()

	require.True(t, disk.IsRepository(t.Context(), repo))
	require.True(t, disk.IsRepository(t.Context(), worktree))
	require.False(t, disk.IsRepository(t.Context(), plain))
	require.False(t, disk.IsRepository(t.Context(), inside))
}
