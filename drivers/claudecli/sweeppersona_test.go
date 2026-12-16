//go:build !windows

package claudecli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func startIn(t *testing.T, dir string, name string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	require.NoError(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	return cmd
}

func running(pid int) bool {
	state, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && len(state) > 0 && state[0] != 'Z'
}

func TestSweep_InAPersonaFolderOnlyAProcessTheEngineLaunchedIsStoppedNotAnOwnersOwnClaudeOrShell(t *testing.T) {
	workspaces, personas, _ := realDirs(t)
	folder := filepath.Join(personas, "celeste")
	bin := t.TempDir()
	script := filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsleep 5\n"), 0o755))
	launched := startIn(t, folder, script, "-p", "--input-format", "stream-json")
	terminal := startIn(t, folder, script, "--resume", "abc")
	shell := startIn(t, folder, "sleep", "60")
	time.Sleep(300 * time.Millisecond)
	r := New(Options{WorkspaceRoot: workspaces, PersonaRoot: personas, SweepGrace: 200 * time.Millisecond})

	swept, err := r.Sweep(t.Context(), folder, "")

	require.NoError(t, err)
	require.Equal(t, 1, swept)
	eventually.Until(t, func() bool { return !running(launched.Process.Pid) }, 5*time.Second, 50*time.Millisecond, "the process the engine launched is stopped")
	require.True(t, running(terminal.Process.Pid), "the owner's own terminal claude in that folder is not touched")
	require.True(t, running(shell.Process.Pid), "an owner's shell in that folder is not touched")
}

func TestSweep_InAnEngineWorktreeOnlyAProcessTheEngineLaunchedIsStoppedNotTheOwnersShellOrEditor(t *testing.T) {
	workspaces, personas, worktree := realDirs(t)
	bin := t.TempDir()
	script := filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsleep 5\n"), 0o755))
	launched := startIn(t, worktree, script, "-p", "--input-format", "stream-json")
	shell := startIn(t, worktree, "sleep", "60")
	time.Sleep(300 * time.Millisecond)
	r := New(Options{WorkspaceRoot: workspaces, PersonaRoot: personas, SweepGrace: 200 * time.Millisecond})

	swept, err := r.Sweep(t.Context(), worktree, "")

	require.NoError(t, err)
	require.Equal(t, 1, swept)
	eventually.Until(t, func() bool { return !running(launched.Process.Pid) }, 5*time.Second, 50*time.Millisecond, "the process the engine launched is stopped")
	require.True(t, running(shell.Process.Pid), "the owner's own process in the worktree is not touched")
}

func TestSweep_InAFolderRootOnlyTheCLIThatCarriesTheRunsSessionIsStoppedNeverASiblingOrTheOwnersProcesses(t *testing.T) {
	workspaces, personas, _ := realDirs(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	bin := t.TempDir()
	script := filepath.Join(bin, "claude")
	require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\nsleep 5\n"), 0o755))
	const mine, sibling = "0d3f5a8e-1c2b-4a6d-9e7f-123456789abc", "7b9c1d2e-3f4a-4b5c-8d6e-abcdef012345"
	left := startIn(t, folder, script, "-p", "--input-format", "stream-json", "--session-id", mine)
	other := startIn(t, folder, script, "-p", "--input-format", "stream-json", "--resume", sibling)
	owners := startIn(t, folder, "sleep", "60")
	time.Sleep(300 * time.Millisecond)
	r := New(Options{WorkspaceRoot: workspaces, PersonaRoot: personas, SweepGrace: 200 * time.Millisecond})

	none, err := r.Sweep(t.Context(), folder, "")
	require.NoError(t, err)
	swept, err := r.Sweep(t.Context(), folder, mine)

	require.NoError(t, err)
	require.Zero(t, none, "with no session nothing in a folder root is swept")
	require.Equal(t, 1, swept)
	eventually.Until(t, func() bool { return !running(left.Process.Pid) }, 5*time.Second, 50*time.Millisecond, "the CLI left over from this run is stopped")
	require.True(t, running(other.Process.Pid), "a sibling task's CLI in the same folder is not touched")
	require.True(t, running(owners.Process.Pid), "the owner's own process in the folder is not touched")
}

func TestSweep_InAWorkspaceEveryProcessWithinItIsStoppedAsBefore(t *testing.T) {
	workspaces, personas, _ := realDirs(t)
	folder := filepath.Join(workspaces, "run-1")
	shell := startIn(t, folder, "sleep", "60")
	time.Sleep(300 * time.Millisecond)
	r := New(Options{WorkspaceRoot: workspaces, PersonaRoot: personas, SweepGrace: 200 * time.Millisecond})

	swept, err := r.Sweep(t.Context(), folder, "")

	require.NoError(t, err)
	require.Equal(t, 1, swept)
	eventually.Until(t, func() bool { return !running(shell.Process.Pid) }, 5*time.Second, 50*time.Millisecond)
}
