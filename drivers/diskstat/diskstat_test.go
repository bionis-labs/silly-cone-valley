package diskstat_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/diskstat"
	"github.com/bionis-labs/silly-cone-valley/usecases/footprint"
)

var _ footprint.Disk = diskstat.Disk{}

func TestInspect_AMissingPathDoesNotExist(t *testing.T) {
	got, err := diskstat.New().Inspect(t.Context(), filepath.Join(t.TempDir(), "nope"))

	require.NoError(t, err)
	require.False(t, got.Exists)
}

func TestInspect_SumsFileSizesAndTakesTheNewestWrite(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), make([]byte, 100), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "b.txt"), make([]byte, 23), 0o600))
	newest := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	require.NoError(t, os.Chtimes(filepath.Join(dir, "sub", "b.txt"), newest, newest))

	got, err := diskstat.New().Inspect(t.Context(), dir)

	require.NoError(t, err)
	require.True(t, got.Exists)
	require.EqualValues(t, 123, got.Bytes)
	require.True(t, got.LastWrite.Equal(newest))
}

func TestInspect_ASymlinkIsNotFollowed(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "big.bin"), make([]byte, 5000), 0o600))
	dir := t.TempDir()
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link")))

	got, err := diskstat.New().Inspect(t.Context(), dir)

	require.NoError(t, err)
	require.Zero(t, got.Bytes)
}

func TestInspect_AStarAtTheEndMatchesEveryFolderWithThatPrefix(t *testing.T) {
	base := t.TempDir()
	for name, size := range map[string]int{"prefix-abc": 10, "prefix-def": 5, "other": 1000} {
		require.NoError(t, os.MkdirAll(filepath.Join(base, name), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(base, name, "f"), make([]byte, size), 0o600))
	}

	got, err := diskstat.New().Inspect(t.Context(), filepath.Join(base, "prefix-*"))

	require.NoError(t, err)
	require.True(t, got.Exists)
	require.EqualValues(t, 15, got.Bytes)
	none, err := diskstat.New().Inspect(t.Context(), filepath.Join(base, "nothing-*"))
	require.NoError(t, err)
	require.False(t, none.Exists)
}
