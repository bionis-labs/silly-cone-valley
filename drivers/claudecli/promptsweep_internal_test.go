package claudecli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSweepPrompts_RemovesOnlyOurOwnPromptFilesThatAreADayOld(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	old := now.Add(-25 * time.Hour)
	file := func(name string, mode os.FileMode, at time.Time) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte("prompt"), mode))
		require.NoError(t, os.Chmod(path, mode))
		require.NoError(t, os.Chtimes(path, at, at))
		return path
	}
	stale := file("scv-prompt-111.md", 0o600, old)
	fresh := file("scv-prompt-222.md", 0o600, now.Add(-time.Hour))
	readable := file("scv-prompt-333.md", 0o644, old)
	other := file("scv-other-444.md", 0o600, old)
	text := file("scv-prompt-555.txt", 0o600, old)
	target := file("kept.md", 0o600, old)
	link := filepath.Join(dir, "scv-prompt-666.md")
	require.NoError(t, os.Symlink(target, link))
	folder := filepath.Join(dir, "scv-prompt-777.md")
	require.NoError(t, os.Mkdir(folder, 0o700))

	swept := sweepPrompts(dir, now)

	require.Equal(t, 1, swept)
	require.NoFileExists(t, stale)
	for _, kept := range []string{fresh, readable, other, text, target, link, folder} {
		_, err := os.Lstat(kept)
		require.NoError(t, err, kept)
	}
}

func TestSweepPrompts_AFolderThatCannotBeReadSweepsNothing(t *testing.T) {
	require.Zero(t, sweepPrompts(filepath.Join(t.TempDir(), "gone"), time.Now()))
}
