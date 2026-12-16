package enginerun_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

func newDir(t *testing.T) (enginerun.Dir, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "run")
	dir, err := enginerun.Open(path)
	require.NoError(t, err)
	return dir, path
}

func TestInfo_RoundTripsAndIsPrivate(t *testing.T) {
	dir, path := newDir(t)
	want := enginerun.Info{PID: 42, Port: 51234, Version: "0.1.0", StartedAt: time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)}

	require.NoError(t, dir.WriteInfo(want))

	got, err := dir.ReadInfo()
	require.NoError(t, err)
	require.Equal(t, want, got)
	if runtime.GOOS != "windows" {
		stat, err := os.Stat(filepath.Join(path, "engine.json"))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), stat.Mode().Perm())
	}
}

func TestReadInfo_WithoutAnEngineIsNotRunning(t *testing.T) {
	dir, _ := newDir(t)

	_, err := dir.ReadInfo()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
	_, err = dir.ReadToken()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}

func TestToken_IsStoredPrivately(t *testing.T) {
	dir, path := newDir(t)

	require.NoError(t, dir.WriteToken("abc123"))

	got, err := dir.ReadToken()
	require.NoError(t, err)
	require.Equal(t, "abc123", got)
	if runtime.GOOS != "windows" {
		stat, err := os.Stat(filepath.Join(path, "ui-token"))
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), stat.Mode().Perm())
	}
}

func TestClear_RemovesTheAddressAndTheToken(t *testing.T) {
	dir, _ := newDir(t)
	require.NoError(t, dir.WriteInfo(enginerun.Info{PID: 1, Port: 2}))
	require.NoError(t, dir.WriteToken("t"))

	require.NoError(t, dir.Clear())
	require.NoError(t, dir.Clear())

	_, err := dir.ReadInfo()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}

func TestLock_AllowsOneHolderAtATime(t *testing.T) {
	dir, _ := newDir(t)
	first, err := dir.Lock()
	require.NoError(t, err)

	_, err = dir.Lock()
	require.ErrorIs(t, err, enginerun.ErrLocked)

	require.NoError(t, first.Release())
	second, err := dir.Lock()
	require.NoError(t, err)
	require.NoError(t, second.Release())
}
