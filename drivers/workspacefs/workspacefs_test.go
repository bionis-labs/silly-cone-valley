package workspacefs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/workspacefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func realTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return dir
}

func TestCreate_MakesTheFolderAndReturnsItsResolvedPath(t *testing.T) {
	base := realTemp(t)
	w := workspacefs.New(filepath.Join(base, "ws"))

	root, err := w.Create(t.Context(), "run-1")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(base, "ws", "run-1"), root)
	require.DirExists(t, root)
}

func TestCreate_IsRepeatableSoAResumeReusesTheFolder(t *testing.T) {
	w := workspacefs.New(filepath.Join(realTemp(t), "ws"))
	first, err := w.Create(t.Context(), "run-1")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(first, "keep.txt"), []byte("x"), 0o600))

	second, err := w.Create(t.Context(), "run-1")

	require.NoError(t, err)
	require.Equal(t, first, second)
	require.FileExists(t, filepath.Join(second, "keep.txt"))
}

func TestCreate_RefusesANameThatIsNotOneFolder(t *testing.T) {
	w := workspacefs.New(filepath.Join(realTemp(t), "ws"))

	for _, name := range []string{"", ".", "..", "a/b", "../escape"} {
		_, err := w.Create(t.Context(), name)
		require.ErrorIs(t, err, run.ErrWorkspaceUnavailable, name)
	}
}

func TestResolve_JoinsARelativePathToTheRoot(t *testing.T) {
	root := realTemp(t)
	w := workspacefs.New(root)

	got, err := w.Resolve(t.Context(), root, "src/new.go")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "src", "new.go"), got)
}

func TestResolve_FollowsASymlinkOutOfTheWorkspace(t *testing.T) {
	root, outside := realTemp(t), realTemp(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "link")))
	w := workspacefs.New(root)

	got, err := w.Resolve(t.Context(), root, "link/secret.txt")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(outside, "secret.txt"), got)
}

func TestResolve_DotDotAfterASymlinkGoesToTheTargetsParent(t *testing.T) {
	root, outside := realTemp(t), realTemp(t)
	require.NoError(t, os.Symlink(outside, filepath.Join(root, "link")))
	w := workspacefs.New(root)

	got, err := w.Resolve(t.Context(), root, "link/../planted.txt")

	require.NoError(t, err)
	require.Equal(t, filepath.Join(filepath.Dir(outside), "planted.txt"), got)
}

func TestResolve_ResolvesAnAbsolutePathThroughASymlinkedFolder(t *testing.T) {
	real, alias := realTemp(t), filepath.Join(realTemp(t), "alias")
	require.NoError(t, os.Symlink(real, alias))
	w := workspacefs.New(real)

	got, err := w.Resolve(t.Context(), real, filepath.Join(alias, "file.txt"))

	require.NoError(t, err)
	require.Equal(t, filepath.Join(real, "file.txt"), got)
}

func TestResolve_RefusesASymlinkLoop(t *testing.T) {
	root := realTemp(t)
	require.NoError(t, os.Symlink(filepath.Join(root, "b"), filepath.Join(root, "a")))
	require.NoError(t, os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "b")))
	w := workspacefs.New(root)

	_, err := w.Resolve(t.Context(), root, "a/file")

	require.ErrorIs(t, err, run.ErrWorkspaceUnavailable)
}

func TestResolve_RefusesARelativeRoot(t *testing.T) {
	w := workspacefs.New(realTemp(t))

	_, err := w.Resolve(t.Context(), "relative/root", "file")

	require.ErrorIs(t, err, run.ErrWorkspaceUnavailable)
}
