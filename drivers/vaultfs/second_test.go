package vaultfs_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func holdLockFor(t *testing.T, lock string) {
	t.Helper()
	require.NoError(t, os.WriteFile(lock, nil, 0o600))
}

func TestGit_ASyncDoesNotConcludeAMergeThatStartedWhileItWaitedForALock(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	g := gitFor(t)
	waiting, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	g.LockWait = func(ctx context.Context) error {
		once.Do(func() { close(waiting) })
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r.vault = openAt(t, r.dir, g)
	r.writeFile(t, "shared.md", "base\n")
	r.commitAll(t, "base")
	r.git(t, "checkout", "-q", "-b", "side")
	r.writeFile(t, "shared.md", "side\n")
	r.commitAll(t, "side")
	r.git(t, "checkout", "-q", "main")
	r.writeFile(t, "shared.md", "main\n")
	r.commitAll(t, "main")
	r.writeFile(t, "owner-edit.md", "x\n")
	lock := filepath.Join(r.dir, ".git", "index.lock")
	holdLockFor(t, lock)
	mainHead := r.head(t)
	done := make(chan error, 1)
	go func() {
		_, err := r.vault.Sync(t.Context(), "")
		done <- err
	}()
	<-waiting
	require.NoError(t, os.Remove(lock))
	merge := exec.Command("git", "-C", r.dir, "-c", "user.name=x", "-c", "user.email=x@y", "merge", "side")
	_ = merge.Run()
	close(release)

	err := <-done

	require.ErrorContains(t, err, "MERGE_HEAD")
	require.FileExists(t, filepath.Join(r.dir, ".git", "MERGE_HEAD"))
	require.Equal(t, mainHead, r.head(t), "no commit was made on top of the owner's merge")
	require.NotEmpty(t, r.git(t, "ls-files", "-u"))
	require.Equal(t, "main\n", r.git(t, "show", "HEAD:shared.md"))
}

func shimGit(t *testing.T) {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed; the vault is a git repository")
	}
	shims := t.TempDir()
	script := "#!/bin/sh\nif [ -e \"$GIT_WORK_TREE/../hang\" ]; then\n" +
		"  sleep 30 &\n  child=$!\n" +
		"  trap 'kill $child 2>/dev/null; rm -f \"$GIT_DIR/index.lock\"; exit 143' TERM\n" +
		"  touch \"$GIT_DIR/index.lock\"\n  wait $child\n  exit 0\nfi\nexec '" + real + "' \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(shims, "git"), []byte(script), 0o755))
	t.Setenv("PATH", shims+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestGit_ACallThatTimesOutIsToldToStopSoGitRemovesItsOwnLocksAndTheReasonSaysSo(t *testing.T) {
	shimGit(t)
	dir := filepath.Join(t.TempDir(), "vault")
	bootstrap, err := vaultfs.Open(dir, gitFor(t))
	require.NoError(t, err)
	require.NoError(t, bootstrap.Close())
	g := gitFor(t)
	g.CallTimeout = 5 * time.Second
	r := rig{dir: dir, vault: openAt(t, dir, g)}
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(dir), "hang"), nil, 0o600))

	note := r.writeNote(t, "Slow git")

	require.Equal(t, "git took too long", note.Uncommitted)
	require.NoFileExists(t, filepath.Join(dir, ".git", "index.lock"), "the call was stopped in a way that lets git clean up")
	require.Equal(t, 1, r.vault.State().Waiting)
}

func TestGit_AnOwnersLiveLockIsNeverRemovedByACommitOrASyncHoweverOldItLooks(t *testing.T) {
	for _, name := range []string{"index.lock", "HEAD.lock", "refs/heads/main.lock"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, r.vault.Close())
			g := gitFor(t)
			g.LockRetry = time.Millisecond
			r.vault = openAt(t, r.dir, g)
			lock := filepath.Join(r.dir, ".git", filepath.FromSlash(name))
			holdLockFor(t, lock)
			old := time.Now().Add(-10 * time.Minute)
			require.NoError(t, os.Chtimes(lock, old, old))

			note := r.writeNote(t, "While the owner commits")
			_, err := r.vault.Sync(t.Context(), "")

			require.Equal(t, "git is busy", note.Uncommitted)
			require.Error(t, err)
			require.FileExists(t, lock)
		})
	}
}

func TestGit_AWaitingWriteThatTheOwnerCommittedAndThenRemovedDoesNotWedgeTheSync(t *testing.T) {
	for name, undo := range map[string]func(t *testing.T, r rig, note records.View){
		"git rm": func(t *testing.T, r rig, note records.View) { r.git(t, "rm", "-q", note.ID+".md") },
		"git mv": func(t *testing.T, r rig, note records.View) { r.git(t, "mv", note.ID+".md", "moved.md") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, r.vault.Close())
			g := gitFor(t)
			g.LockRetry = time.Millisecond
			r.vault = openAt(t, r.dir, g)
			lock := filepath.Join(r.dir, ".git", "refs", "heads", "main.lock")
			holdLockFor(t, lock)
			note := r.writeNote(t, "Pending")
			require.Equal(t, "git is busy", note.Uncommitted)
			require.NoError(t, os.Remove(lock))
			r.git(t, "commit", "-q", "-m", "plugin backup")
			undo(t, r, note)
			r.writeFile(t, "later-owner-edit.md", "x\n")

			for range 2 {
				_, err := r.vault.Sync(t.Context(), "")
				require.NoError(t, err)
			}

			require.Equal(t, 0, r.vault.State().Waiting)
			require.Empty(t, r.git(t, "status", "--porcelain"))
			require.Equal(t, "owner", r.last(t, "%an"))
			require.Contains(t, r.git(t, "ls-files"), "later-owner-edit.md")
		})
	}
}

func TestGit_AWaitingWriteWhoseFileIsAlreadyCleanDrainsWithoutAnotherCommit(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	g := gitFor(t)
	g.LockRetry = time.Millisecond
	r.vault = openAt(t, r.dir, g)
	lock := filepath.Join(r.dir, ".git", "refs", "heads", "main.lock")
	holdLockFor(t, lock)
	note := r.writeNote(t, "Pending")
	require.Equal(t, 1, r.vault.State().Waiting)
	require.NoError(t, os.Remove(lock))
	r.git(t, "commit", "-q", "-m", "plugin backup")
	count := r.commitCount(t)

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, 0, r.vault.State().Waiting)
	require.Equal(t, count, r.commitCount(t))
	require.Contains(t, r.git(t, "ls-files"), note.ID+".md")
}

func TestGit_ADetachedHeadStopsCommitsSoNoNoteLandsOnACommitNoBranchHolds(t *testing.T) {
	r := newRig(t)
	r.writeNote(t, "One")
	r.writeNote(t, "Two")
	r.git(t, "checkout", "-q", "--detach", "HEAD~1")
	detached := r.head(t)

	note := r.writeNote(t, "While detached")
	_, err := r.vault.Sync(t.Context(), "")

	require.Equal(t, "git is on a detached HEAD", note.Uncommitted)
	require.Contains(t, r.vault.State().Problem, "detached")
	require.ErrorContains(t, err, "detached")
	require.Equal(t, detached, r.head(t), "nothing was committed on the detached commit")
	require.Equal(t, 1, r.vault.State().Waiting)

	r.git(t, "checkout", "-q", "main")
	require.FileExists(t, filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md"))
	_, err = r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, "dinesh", r.last(t, "%an"))
	require.Equal(t, []string{note.ID + ".md"}, r.changedIn(t, "HEAD"))
	require.Equal(t, vaultfs.State{}, r.vault.State())
}

func TestGit_TheProblemStaysVisibleAndTheWaitingCountGrowsWhileCommitsKeepFailing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o700))
	vault := openAt(t, dir, gitFor(t))
	svc := records.New(vault, vault, testEnv{})

	for want := 1; want <= 2; want++ {
		_, err := svc.Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Saved anyway", Body: "x", At: morning})
		require.NoError(t, err)

		require.NotEmpty(t, vault.State().Problem)
		require.Equal(t, want, vault.State().Waiting)
	}
	_, err := vault.Sync(t.Context(), "")
	require.Error(t, err)
	require.NotEmpty(t, vault.State().Problem)
}

func TestGit_AStaleLockOfTheBranchHeadPointsAtIsClearedAtStartWhateverTheBranchIsCalled(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	r.git(t, "checkout", "-q", "-b", "feature/work")
	r.writeFile(t, "left.md", "left\n")
	lock := filepath.Join(r.dir, ".git", "refs", "heads", "feature", "work.lock")
	holdLockFor(t, lock)
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(lock, old, old))

	reopened := openAt(t, r.dir, gitFor(t))

	require.NoFileExists(t, lock)
	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "feature/work", strings.TrimSpace(r.git(t, "rev-parse", "--abbrev-ref", "HEAD")))
}

func TestGit_LogStillWorksWhileTheOwnerIsInTheMiddleOfAMerge(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Readable")
	conflictedMerge(t, r)

	revisions, err := r.vault.Log(t.Context(), note.ID+".md", 5)

	require.NoError(t, err)
	require.Len(t, revisions, 1)
	require.Equal(t, "dinesh", revisions[0].Author)
}

func TestGit_ACommitAndALogAreReadBackAsUTF8EvenWhenTheConfigAsksForAnotherEncoding(t *testing.T) {
	r := newRig(t)
	appendConfig(t, r.dir, "[i18n]\n\tcommitEncoding = UTF-16LE\n\tlogOutputEncoding = UTF-16\n")

	note := r.writeNote(t, "Café ☕")
	revisions, err := r.vault.Log(t.Context(), note.ID+".md", 5)

	require.NoError(t, err)
	require.Len(t, revisions, 1)
	require.Equal(t, "note: Café ☕", revisions[0].Subject)
	require.NotContains(t, r.git(t, "cat-file", "commit", "HEAD"), "\nencoding ")
}

func TestGit_ACleanVaultIsReadWithoutTheIndexBeingRewrittenUnderTheOwnersGit(t *testing.T) {
	r := newRig(t)
	r.writeFile(t, "a.md", "a\n")
	_, err := r.vault.Sync(t.Context(), "")
	require.NoError(t, err)
	index := filepath.Join(r.dir, ".git", "index")
	before, err := os.ReadFile(index)
	require.NoError(t, err)
	later := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(filepath.Join(r.dir, "a.md"), later, later))

	_, err = r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	after, err := os.ReadFile(index)
	require.NoError(t, err)
	require.Equal(t, before, after, "status did not take the index lock to refresh it")
}
