//go:build !windows

package claudecli_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func runningNow(pid int) bool {
	state, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && len(state) > 0 && state[0] != 'Z'
}

func TestInPlace_TwoSessionsShareAFolderRootAndStoppingThemSweepsNothingStartedThere(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder, personas := filepath.Join(base, "notes"), filepath.Join(base, "persona")
	require.NoError(t, os.MkdirAll(folder, 0o755))
	require.NoError(t, os.MkdirAll(personas, 0o755))
	script := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsleep 30\n"), 0o755))
	var started []*exec.Cmd
	for _, args := range [][]string{{script, "-p", "--input-format", "stream-json"}, {"sleep", "30"}} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = folder
		require.NoError(t, cmd.Start())
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		})
		started = append(started, cmd)
	}
	rt := fakeRuntime("echo", func(o *claudecli.Options) { o.PersonaRoot, o.SweepGrace = personas, 200*time.Millisecond })
	spec := func() run.SessionSpec {
		return run.SessionSpec{ID: uuid.New().String(), Dir: folder, Model: "fake", Regular: true, InPlace: true, Controller: newController()}
	}

	first, err := rt.Start(t.Context(), spec())
	require.NoError(t, err)
	second, err := rt.Start(t.Context(), spec())
	require.NoError(t, err, "a second task in the same folder root starts beside the first")
	exclusive := spec()
	exclusive.InPlace = false
	_, err = rt.Start(t.Context(), exclusive)
	require.Error(t, err, "a session that is not in place never runs in a folder root")

	for _, s := range []run.Session{first, second} {
		info, err := s.Stop(context.Background(), time.Second)
		require.NoError(t, err)
		require.Zero(t, info.Swept)
	}
	time.Sleep(300 * time.Millisecond)
	for _, cmd := range started {
		require.True(t, runningNow(cmd.Process.Pid), "a process started in the folder outlives the sessions: %v", cmd.Args)
	}
}
