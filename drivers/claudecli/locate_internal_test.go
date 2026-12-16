package claudecli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func plant(t *testing.T, path string, mode os.FileMode) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), mode))
	return path
}

func TestLocate_AnExplicitBinaryAndAnAbsolutePathAreNeverSearchedOrChanged(t *testing.T) {
	home := t.TempDir()
	plant(t, filepath.Join(home, ".local", "bin", "claude"), 0o755)

	require.Equal(t, "claude", locate("claude", true, nil, home, nil), "an explicit bare name is the owner's choice")
	require.Equal(t, "/nowhere/claude", locate("/nowhere/claude", false, nil, home, nil))
	require.Equal(t, "/nowhere/claude", locate("/nowhere/claude", true, nil, home, nil))
}

func TestLocate_APathHitWinsOverTheUsualFoldersAndComesBackAbsolute(t *testing.T) {
	home, onPath := t.TempDir(), t.TempDir()
	plant(t, filepath.Join(home, ".local", "bin", "claude"), 0o755)
	want := plant(t, filepath.Join(onPath, "claude"), 0o755)

	require.Equal(t, want, locate("claude", false, []string{"PATH=" + onPath}, home, nil))
}

func TestLocate_APathListIsSearchedInOrderAndARelativeEntryIsNeverUsed(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	plant(t, filepath.Join(second, "claude"), 0o755)
	want := plant(t, filepath.Join(first, "claude"), 0o755)
	list := string(os.PathListSeparator)

	require.Equal(t, want, locate("claude", false, []string{"PATH=" + first + list + second}, "", nil))
	require.Equal(t, filepath.Join(second, "claude"), locate("claude", false, []string{"PATH=" + filepath.Join(first, "nope") + list + second}, "", nil))

	dir := t.TempDir()
	plant(t, filepath.Join(dir, "bin", "claude"), 0o755)
	t.Chdir(dir)
	require.Equal(t, "claude", locate("claude", false, []string{"PATH=." + list + "bin" + list}, "", nil), "the workspace is never on the search path")
}

func TestLocate_AnyPathWithASeparatorIsTakenAsItIsEvenWhereASearchFolderWouldHaveItInside(t *testing.T) {
	onPath := t.TempDir()
	plant(t, filepath.Join(onPath, "sub", "claude"), 0o755)
	t.Chdir(onPath)

	require.Equal(t, "/sub/claude", locate("/sub/claude", false, []string{"PATH=" + onPath}, "", nil))
	require.Equal(t, "sub/claude", locate("sub/claude", false, []string{"PATH=" + onPath}, "", nil))
}

func TestLocate_TheUsualFoldersAreTriedInOrderWhenThePathHasNothing(t *testing.T) {
	home, system1, system2 := t.TempDir(), t.TempDir(), t.TempDir()
	empty := []string{"PATH=" + t.TempDir()}
	steps := []struct{ plant, want string }{
		{filepath.Join(system2, "claude"), filepath.Join(system2, "claude")},
		{filepath.Join(system1, "claude"), filepath.Join(system1, "claude")},
		{filepath.Join(home, ".claude", "local", "claude"), filepath.Join(home, ".claude", "local", "claude")},
		{filepath.Join(home, ".local", "bin", "claude"), filepath.Join(home, ".local", "bin", "claude")},
	}
	for _, step := range steps {
		plant(t, step.plant, 0o755)

		require.Equal(t, step.want, locate("claude", false, empty, home, []string{system1, system2}))
	}
}

func TestLocate_TheDefaultFoldersAreTheOwnersFourInTheirOrder(t *testing.T) {
	require.Equal(t, []string{"/home/o/.local/bin", "/home/o/.claude/local", "/opt/homebrew/bin", "/usr/local/bin"}, usualFolders("/home/o", systemFolders))
	require.Equal(t, []string{"/opt/homebrew/bin", "/usr/local/bin"}, usualFolders("", systemFolders))
}

func TestLocate_AFileThatCannotRunAndADirectoryAreSkippedForTheNextFolder(t *testing.T) {
	home := t.TempDir()
	plant(t, filepath.Join(home, ".local", "bin", "claude"), 0o644)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".claude", "local", "claude"), 0o755))

	require.Equal(t, "claude", locate("claude", false, nil, home, nil), "nothing usable anywhere is the bare name, for the check to call missing")

	want := plant(t, filepath.Join(t.TempDir(), "claude"), 0o755)
	require.Equal(t, want, locate("claude", false, []string{"PATH=" + filepath.Dir(want)}, home, nil), "the one that can run wins over the one that cannot")
	require.Equal(t, want, locate("claude", false, nil, home, []string{filepath.Dir(want)}), "so does a system folder after them")
}
