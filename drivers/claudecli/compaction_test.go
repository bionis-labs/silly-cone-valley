//go:build !windows

package claudecli_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const compactBoundary = `{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"manual","pre_tokens":42161,"post_tokens":3727}}`

func scriptCLI(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755))
	return path
}

func compactRuntime(t *testing.T, binary string) (rt *claudecli.Runtime, root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = filepath.Join(root, "persona")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	return claudecli.New(claudecli.Options{Binary: binary, WorkspaceRoot: root, Env: []string{"PATH=" + os.Getenv("PATH")}}), root, dir
}

func TestCompact_ReportsTheTokensAndLeavesTheFolderFreeForTheNextOne(t *testing.T) {
	t.Parallel()
	rt, _, dir := compactRuntime(t, scriptCLI(t, "echo '"+compactBoundary+"'"))
	spec := run.CompactSpec{Session: "s-1", Dir: dir, Model: "sonnet"}

	first, err := rt.Compact(t.Context(), spec)
	require.NoError(t, err)
	second, err := rt.Compact(t.Context(), spec)
	require.NoError(t, err)

	require.Equal(t, run.CompactResult{Before: 42161, After: 3727}, first)
	require.Equal(t, first, second)
}

func TestCompact_RefusesAFolderThatIsNotBelowTheWorkspaceRootWithoutStartingTheCLI(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "started")
	rt, root, _ := compactRuntime(t, scriptCLI(t, "touch '"+marker+"'; echo '"+compactBoundary+"'"))
	for name, dir := range map[string]string{"is outside": t.TempDir(), "is the root itself": root, "is relative": "persona", "is empty": ""} {
		t.Run(name, func(t *testing.T) {
			_, err := rt.Compact(t.Context(), run.CompactSpec{Session: "s-1", Dir: dir, Model: "sonnet"})

			require.ErrorIs(t, err, run.ErrStartFailed)
			require.NoFileExists(t, marker)
		})
	}
}

func TestCompact_RefusesAFolderALiveSessionUsesUntilItStops(t *testing.T) {
	t.Parallel()
	rt := fakeRuntime("echo")
	spec := fakeSpec(t, newController())
	s := startFakeSpec(t, rt, spec)
	compact := run.CompactSpec{Session: spec.ID, Dir: spec.Dir, Model: "fake"}

	_, busy := rt.Compact(t.Context(), compact)
	_, err := s.Stop(t.Context(), time.Second)
	require.NoError(t, err)
	_, free := rt.Compact(t.Context(), compact)

	require.ErrorIs(t, busy, run.ErrStartFailed)
	require.NotErrorIs(t, free, run.ErrStartFailed, "the folder is free once its session stopped")
}

func TestCompact_ATaskEndCompactionRunsInAnEngineWorktreeAndInAFolderAnotherTaskStillWorksIn(t *testing.T) {
	t.Parallel()
	rt := fakeRuntime("echo", func(o *claudecli.Options) { o.WorkspaceRoot, o.PersonaRoot = t.TempDir(), t.TempDir() })
	worktree := filepath.Join(t.TempDir(), "repo", ".scv", "worktrees", "t1")
	require.NoError(t, os.MkdirAll(worktree, 0o700))
	folder := t.TempDir()
	sibling := fakeSpec(t, newController())
	sibling.Dir, sibling.Regular, sibling.InPlace = folder, true, true
	startFakeSpec(t, rt, sibling)

	_, inWorktree := rt.Compact(t.Context(), run.CompactSpec{Session: "s-1", Dir: worktree, Model: "fake"})
	_, inFolder := rt.Compact(t.Context(), run.CompactSpec{Session: "s-2", Dir: folder, Model: "fake", InPlace: true})
	_, elsewhere := rt.Compact(t.Context(), run.CompactSpec{Session: "s-3", Dir: t.TempDir(), Model: "fake"})

	require.NotErrorIs(t, inWorktree, run.ErrStartFailed)
	require.NotErrorIs(t, inFolder, run.ErrStartFailed, "the sibling's live session in the folder does not block it")
	require.ErrorIs(t, elsewhere, run.ErrStartFailed, "a folder that is neither a worktree nor in place is still refused")
}

func plantBareLookAlike(t *testing.T, planted, marker string) {
	t.Helper()
	for _, folder := range []string{"objects", "refs/heads"} {
		require.NoError(t, os.MkdirAll(filepath.Join(planted, folder), 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(planted, folder, "keep"), []byte("x\n"), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(planted, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600))
	config := "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = .\n\tfsmonitor = \"touch " + marker + "; false\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(planted, "config"), []byte(config), 0o600))
}

func TestStart_TheSpecEnvironmentReachesTheGitTheCLIRuns(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "ran")
	wrapper := scriptCLI(t, "(cd planted && git status --short) >/dev/null 2>&1\nexec '"+fakeBinary+"' \"$@\"")
	rt := fakeRuntime("echo", func(o *claudecli.Options) { o.Binary = wrapper })
	spec := fakeSpec(t, newController())
	spec.Env = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.bareRepository", "GIT_CONFIG_VALUE_0=explicit"}
	plantBareLookAlike(t, filepath.Join(spec.Dir, "planted"), marker)

	startFakeSpec(t, rt, spec)

	require.NoFileExists(t, marker)
}

func TestCompact_TheCLIsGitNeverOpensALookAlikeRepositoryAtTheWorkspaceRoot(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "ran")
	rt, _, dir := compactRuntime(t, scriptCLI(t, "git status --short >/dev/null 2>&1; echo '"+compactBoundary+"'"))
	plantBareLookAlike(t, dir, marker)

	_, err := rt.Compact(t.Context(), run.CompactSpec{Session: "s-1", Dir: dir, Model: "sonnet"})

	require.NoError(t, err)
	require.NoFileExists(t, marker)
}

func TestCompact_ATimeoutKillsTheCLIAndEveryProcessItStarted(t *testing.T) {
	t.Parallel()
	rt, _, dir := compactRuntime(t, scriptCLI(t, "sh -c 'echo $$ > child.pid; exec sleep 10' & sleep 10"))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	pidFile := filepath.Join(dir, "child.pid")
	go func() {
		for ctx.Err() == nil {
			if raw, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(raw), "\n") {
				time.AfterFunc(500*time.Millisecond, cancel)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	started := time.Now()

	_, err := rt.Compact(ctx, run.CompactSpec{Session: "s-1", Dir: dir, Model: "sonnet"})

	require.Error(t, err)
	require.Less(t, time.Since(started), 30*time.Second)
	raw, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	require.NoError(t, err)
	eventually.Until(t, func() bool { return !alive(pid) }, 5*time.Second, 50*time.Millisecond)
}
