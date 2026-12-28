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

func TestInPlace_ASessionInARepositoryUnderAFolderRootRunsBesideTheOneInTheFolder(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	folder := filepath.Join(base, "development")
	worktree := filepath.Join(folder, "shop", ".scv", "worktrees", "task-1")
	personas := filepath.Join(base, "persona")
	require.NoError(t, os.MkdirAll(worktree, 0o755))
	require.NoError(t, os.MkdirAll(personas, 0o755))
	script := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsleep 30\n"), 0o755))
	around := run.SessionSpec{Dir: folder, InPlace: true}
	inside := run.SessionSpec{Dir: worktree}
	for _, tc := range []struct {
		name  string
		order []run.SessionSpec
	}{
		{"the folder first", []run.SessionSpec{around, inside}},
		{"the repository first", []run.SessionSpec{inside, around}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := fakeRuntime("echo", func(o *claudecli.Options) { o.PersonaRoot, o.SweepGrace = personas, 200*time.Millisecond })
			sessions := map[string]run.Session{}
			for _, spec := range tc.order {
				spec.ID, spec.Model, spec.Regular, spec.Controller = uuid.New().String(), "fake", true, newController()
				session, err := rt.Start(t.Context(), spec)
				require.NoError(t, err)
				sessions[spec.Dir] = session
			}
			left := exec.Command(script, "-p", "--input-format", "stream-json")
			left.Dir = worktree
			require.NoError(t, left.Start())
			gone := make(chan struct{})
			go func() {
				_, _ = left.Process.Wait()
				close(gone)
			}()
			t.Cleanup(func() { _ = left.Process.Kill() })

			info, err := sessions[worktree].Stop(context.Background(), time.Second)
			require.NoError(t, err)
			require.GreaterOrEqual(t, info.Swept, 1, "the repository's own leftovers are swept while the folder's session lives")
			select {
			case <-gone:
			case <-time.After(5 * time.Second):
				require.Fail(t, "the process left in the worktree still runs")
			}
			_, err = sessions[folder].Stop(context.Background(), time.Second)
			require.NoError(t, err)
		})
	}
}
