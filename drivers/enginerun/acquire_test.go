package enginerun_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func TestAcquire_ClearsWhatACrashedEngineLeftBehind(t *testing.T) {
	dir, _ := newDir(t)
	plantStaleFiles(t, dir, 51111)

	lock, err := dir.Acquire()

	require.NoError(t, err)
	defer lock.Release()
	_, err = dir.ReadInfo()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
	_, err = dir.ReadToken()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}

func TestAcquire_WaitsOutALockThatOnlyAProbeHeldForAnInstant(t *testing.T) {
	dir, _ := newDir(t)
	probe, err := dir.Lock()
	require.NoError(t, err)
	go func() {
		time.Sleep(60 * time.Millisecond)
		_ = probe.Release()
	}()

	lock, err := dir.Acquire()

	require.NoError(t, err)
	require.NoError(t, lock.Release())
}

func TestAcquire_ALockHeldByALiveEngineIsRefusedAfterAShortWait(t *testing.T) {
	dir, _ := newDir(t)
	live, err := dir.Lock()
	require.NoError(t, err)
	defer live.Release()
	plantStaleFiles(t, dir, 51111)
	started := time.Now()

	_, err = dir.Acquire()

	require.ErrorIs(t, err, enginerun.ErrLocked)
	require.GreaterOrEqual(t, time.Since(started), 150*time.Millisecond)
	require.Less(t, time.Since(started), 2*time.Second)
	_, err = dir.ReadInfo()
	require.NoError(t, err, "a refused start never touches the live engine's files")
}

func TestPublish_NothingHandsOutTheAddressOnceTheEngineStartsToDrain(t *testing.T) {
	dir, _ := newDir(t)
	lock, err := dir.Acquire()
	require.NoError(t, err)
	defer lock.Release()
	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, dir.Publish(ctx, "live-token", enginerun.Info{PID: 42, Port: 51111}))
	info, token, err := dir.Published(nil)
	require.NoError(t, err)
	require.Equal(t, 51111, info.Port)
	require.Equal(t, "live-token", token)

	cancel()

	eventually.Until(t, func() bool {
		_, _, err := dir.Published(nil)
		return err != nil
	}, 2*time.Second, 5*time.Millisecond, "the lock is still held while the engine drains, and the address is already gone")
	running, err := dir.Running()
	require.NoError(t, err)
	require.True(t, running)
}
