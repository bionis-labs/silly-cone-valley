package vaultfs_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/vaultfs"
	"github.com/bionis-labs/silly-cone-valley/usecases/records"
)

func looseObjects(t *testing.T, dir string, n int) {
	t.Helper()
	files := t.TempDir()
	var list bytes.Buffer
	for i := range n {
		name := filepath.Join(files, fmt.Sprintf("blob-%d", i))
		require.NoError(t, os.WriteFile(name, fmt.Appendf(nil, "loose object %d", i), 0o644))
		list.WriteString(name + "\n")
	}
	cmd := exec.Command("git", "-C", dir, "-c", "core.hooksPath=/dev/null", "hash-object", "-w", "--stdin-paths")
	cmd.Stdin = &list
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func appendConfig(t *testing.T, dir, text string) {
	t.Helper()
	file, err := os.OpenFile(filepath.Join(dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	require.NoError(t, err)
	_, err = file.WriteString(text)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func (r rig) writeFile(t *testing.T, rel, content string) {
	t.Helper()
	full := filepath.Join(r.dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

func (r rig) commitAll(t *testing.T, message string) {
	t.Helper()
	r.git(t, "add", "-A")
	r.git(t, "commit", "-q", "-m", message)
}

func TestGit_AnOwnersStagedRenameIsCommittedCleanlyByASyncAndLogFollowsIt(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Before the move")
	moved := "personas/dinesh/notes/20261127-093000-after-the-move.md"
	r.git(t, "mv", note.ID+".md", moved)

	changes, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Empty(t, r.git(t, "status", "--porcelain"))
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "owner: 2 files edited", r.last(t, "%s"), "a move is counted as the file that went and the file that came")
	require.Equal(t, r.head(t), changes.Head)
	revisions, err := r.vault.Log(t.Context(), moved, 10)
	require.NoError(t, err)
	require.Len(t, revisions, 2, "the history of the moved record includes what came before the move")
	require.Equal(t, "dinesh", revisions[1].Author)
}

func TestGit_AnOwnersStagedDeleteIsCommittedAtTheNextStartInsteadOfStoppingIt(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Delete me")
	r.git(t, "rm", "-q", note.ID+".md")
	require.NoError(t, r.vault.Close())

	reopened := openAt(t, r.dir, gitFor(t))

	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, []string{note.ID + ".md"}, r.changedIn(t, "HEAD"))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestGit_AFileTheOwnerStagedAndThenDeletedLeavesNothingToCommitAndNoLoop(t *testing.T) {
	r := newRig(t)
	r.writeFile(t, "x.md", "x\n")
	r.git(t, "add", "x.md")
	require.NoError(t, os.Remove(filepath.Join(r.dir, "x.md")))
	before := r.commitCount(t)

	for range 2 {
		_, err := r.vault.Sync(t.Context(), "")
		require.NoError(t, err)
	}

	require.Equal(t, before, r.commitCount(t))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestGit_ADeleteTheOwnerDidNotStageIsCommittedAsOwner(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "Gone")
	require.NoError(t, os.Remove(filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md")))

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, "owner", r.last(t, "%an"))
	require.Equal(t, "owner: 1 file edited", r.last(t, "%s"))
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestGit_ARecordTheOwnerDeletedWhileItsCommitWasWaitingDoesNotWedgeTheSync(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	g := gitFor(t)
	g.LockRetry = time.Millisecond
	r.vault = openAt(t, r.dir, g)
	lock := filepath.Join(r.dir, ".git", "refs", "heads", "main.lock")
	require.NoError(t, os.WriteFile(lock, nil, 0o600))
	note := r.writeNote(t, "Staged then deleted")
	require.Equal(t, "git is busy", note.Uncommitted)
	require.Contains(t, r.git(t, "status", "--porcelain"), "A  "+note.ID+".md", "the add went through and the commit did not")
	require.NoError(t, os.Remove(lock))
	require.NoError(t, os.Remove(filepath.Join(r.dir, filepath.FromSlash(note.ID)+".md")))

	for range 2 {
		_, err := r.vault.Sync(t.Context(), "")
		require.NoError(t, err)
	}

	require.Equal(t, 0, r.vault.State().Waiting)
	require.Empty(t, r.git(t, "status", "--porcelain"))
}

func TestGit_AnEmptyGitFolderDoesNotStopTheEngineAndTheStateShowsTheProblem(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".git"), 0o700))

	vault := openAt(t, dir, gitFor(t))

	require.NotEmpty(t, vault.State().Problem)
	note, err := records.New(vault, vault, testEnv{}).Write(t.Context(), records.Draft{Type: "note", Author: "dinesh", Title: "Saved anyway", Body: "x", At: morning})
	require.NoError(t, err)
	require.Equal(t, "git failed", note.Uncommitted)
	require.FileExists(t, filepath.Join(dir, filepath.FromSlash(note.ID)+".md"))
}

func TestGit_AStaleReferenceLockIsClearedAtStartSoLeftoversAreCommittedAndOpenSucceeds(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	r.writeFile(t, "left.md", "left\n")
	lock := filepath.Join(r.dir, ".git", "refs", "heads", "main.lock")
	require.NoError(t, os.WriteFile(lock, nil, 0o600))
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(lock, old, old))

	reopened := openAt(t, r.dir, gitFor(t))

	require.NoFileExists(t, lock)
	require.Equal(t, vaultfs.State{}, reopened.State())
	require.Equal(t, "owner", r.last(t, "%an"))
}

func TestGit_AFreshReferenceLockHeldByAnotherToolLeavesTheWritePendingWithoutAnErrorToTheWriter(t *testing.T) {
	for _, name := range []string{"HEAD.lock", "refs/heads/main.lock"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			require.NoError(t, r.vault.Close())
			g := gitFor(t)
			g.LockRetry = time.Millisecond
			r.vault = openAt(t, r.dir, g)
			lock := filepath.Join(r.dir, ".git", filepath.FromSlash(name))
			require.NoError(t, os.WriteFile(lock, nil, 0o600))
			before := r.commitCount(t)

			note := r.writeNote(t, "Waits for the ref")

			require.Equal(t, "git is busy", note.Uncommitted)
			require.FileExists(t, lock)
			require.Equal(t, 1, r.vault.State().Waiting)
			require.Equal(t, before, r.commitCount(t))
			require.NoError(t, os.Remove(lock))
			_, err := r.vault.Sync(t.Context(), "")
			require.NoError(t, err)
			require.Equal(t, before+1, r.commitCount(t))
			require.Equal(t, "dinesh", r.last(t, "%an"))
			require.Equal(t, 0, r.vault.State().Waiting)
		})
	}
}

func conflictedMerge(t *testing.T, r rig) {
	t.Helper()
	r.writeFile(t, "shared.md", "base\n")
	r.commitAll(t, "base")
	r.git(t, "checkout", "-q", "-b", "side")
	r.writeFile(t, "shared.md", "side\n")
	r.commitAll(t, "side")
	r.git(t, "checkout", "-q", "main")
	r.writeFile(t, "shared.md", "main\n")
	r.commitAll(t, "main")
	cmd := exec.Command("git", "-C", r.dir, "-c", "user.name=x", "-c", "user.email=x@y", "merge", "side")
	_ = cmd.Run()
	require.NotEmpty(t, r.git(t, "ls-files", "-u"), "the merge is conflicted")
}

func TestGit_AMergeTheOwnerIsInTheMiddleOfIsNeverConcludedByTheEngine(t *testing.T) {
	r := newRig(t)
	conflictedMerge(t, r)
	count := r.commitCount(t)

	_, err := r.vault.Sync(t.Context(), "")
	require.ErrorContains(t, err, "MERGE_HEAD")
	note := r.writeNote(t, "During the merge")
	require.Equal(t, "merge in progress", note.Uncommitted)
	require.Contains(t, r.vault.State().Problem, "merge")
	require.Equal(t, 1, r.vault.State().Waiting)
	require.NoError(t, r.vault.Close())
	reopened := openAt(t, r.dir, gitFor(t))
	r.vault = reopened

	require.Contains(t, reopened.State().Problem, "merge")
	require.Equal(t, count, r.commitCount(t), "nothing was committed")
	require.NotEmpty(t, r.git(t, "ls-files", "-u"), "the conflict is still the owner's to resolve")
	require.FileExists(t, filepath.Join(r.dir, ".git", "MERGE_HEAD"))
}

func TestGit_AfterTheOwnerFinishesTheMergeTheNextSyncCommitsTheWaitingNote(t *testing.T) {
	r := newRig(t)
	conflictedMerge(t, r)
	note := r.writeNote(t, "During the merge")
	require.Equal(t, "merge in progress", note.Uncommitted)
	r.writeFile(t, "shared.md", "resolved\n")
	r.git(t, "add", "shared.md")
	r.git(t, "-c", "user.name=x", "-c", "user.email=x@y", "commit", "-q", "-m", "merge done")

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, "dinesh", r.last(t, "%an"))
	require.Equal(t, []string{note.ID + ".md"}, r.changedIn(t, "HEAD"))
	require.Equal(t, vaultfs.State{}, r.vault.State())
}

func TestGit_EveryKindOfUnfinishedGitWorkStopsCommitsUntilItIsGone(t *testing.T) {
	reasons := map[string]string{
		"MERGE_HEAD": "merge in progress", "CHERRY_PICK_HEAD": "cherry-pick in progress", "REVERT_HEAD": "revert in progress",
		"rebase-merge": "rebase in progress", "rebase-apply": "rebase in progress",
	}
	for marker, reason := range reasons {
		t.Run(marker, func(t *testing.T) {
			r := newRig(t)
			planted := filepath.Join(r.dir, ".git", marker)
			if strings.HasPrefix(marker, "rebase") {
				require.NoError(t, os.MkdirAll(planted, 0o755))
			} else {
				require.NoError(t, os.WriteFile(planted, []byte(r.head(t)+"\n"), 0o644))
			}
			r.writeFile(t, "by-hand.md", "x\n")
			before := r.commitCount(t)

			_, err := r.vault.Sync(t.Context(), "")

			require.ErrorContains(t, err, marker)
			require.Equal(t, reason, r.writeNote(t, "While it lasts").Uncommitted)
			require.Equal(t, before, r.commitCount(t))
			require.NoError(t, os.RemoveAll(planted))
			_, err = r.vault.Sync(t.Context(), "")
			require.NoError(t, err)
			require.Equal(t, before+2, r.commitCount(t), "the waiting note and the owner's file, each in its own commit")
		})
	}
}

func TestGit_ASyncRunningAsFastAsItCanNeverTakesARecordAwayFromItsAuthor(t *testing.T) {
	syncRacingWriters(t, func(i int) string { return fmt.Sprintf("Race %d", i) })
}

func TestGit_ASyncRunningAsFastAsItCanNeverTakesARecordAwayFromItsAuthorWhenEveryWriterUsesOneTitle(t *testing.T) {
	syncRacingWriters(t, func(int) string { return "One title" })
}

func syncRacingWriters(t *testing.T, title func(int) string) {
	t.Helper()
	r := newRig(t)
	svc := r.service()
	ctx, cancel := context.WithCancel(context.Background())
	var syncing sync.WaitGroup
	syncing.Go(func() {
		for ctx.Err() == nil {
			_, _ = r.vault.Sync(ctx, "")
		}
	})
	const writers = 60
	var writing sync.WaitGroup
	views := make([]records.View, writers)
	for i := range writers {
		writing.Go(func() {
			view, err := svc.Write(context.Background(), records.Draft{Type: "note", Author: "dinesh", Title: title(i), Body: "x", Run: runUUID, At: morning})
			require.NoError(t, err)
			views[i] = view
		})
	}
	writing.Wait()
	cancel()
	syncing.Wait()

	for _, view := range views {
		require.Empty(t, view.Uncommitted)
		authors := strings.Fields(r.git(t, "log", "--format=%an", "--", view.ID+".md"))
		require.Equal(t, "dinesh", authors[len(authors)-1], "the first commit of %s", view.ID)
	}
}

func TestGit_ATemporaryFileIsIgnoredEvenWhenTheOwnersGitignoreSaysNothingAboutIt(t *testing.T) {
	r := newRig(t)
	r.writeFile(t, ".gitignore", ".obsidian/\n")
	r.writeFile(t, ".tmp-CRASH", "half")
	r.writeFile(t, "personas/dinesh/notes/.tmp-NESTED", "half")
	r.writeFile(t, "by-hand.md", "x\n")

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	tracked := r.git(t, "ls-files")
	require.NotContains(t, tracked, ".tmp-")
	require.Contains(t, tracked, "by-hand.md")
}

func TestGit_ATemporaryFileInAVaultThatAlreadyHadItsOwnGitignoreIsNotInTheFirstCommit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vault")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("secret/\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".tmp-CRASH"), []byte("half"), 0o644))

	vault := openAt(t, dir, gitFor(t))

	tracked := gitIn(t, dir, "ls-files")
	require.NotContains(t, tracked, ".tmp-")
	require.Contains(t, tracked, "README.md")
	require.Equal(t, vaultfs.State{}, vault.State())
}

func TestGit_AFileStaysByteForByteEvenWhenTheConfigAsksForLineEndingChanges(t *testing.T) {
	r := newRig(t)
	appendConfig(t, r.dir, "[core]\n\tautocrlf = true\n\tsafecrlf = false\n")
	content := "line one\r\nline two\r\n"
	r.writeFile(t, "windows.md", content)

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
	require.Equal(t, content, r.git(t, "show", "HEAD:windows.md"))
}

func TestGit_ACommitMessageIsKeptAsWrittenEvenWhenTheConfigStripsCommentLines(t *testing.T) {
	r := newRig(t)
	appendConfig(t, r.dir, "[commit]\n\tcleanup = strip\n")
	id, err := r.vault.Create(t.Context(), noteRecord(t, "dinesh", "Hash", "x", morning))
	require.NoError(t, err)

	require.NoError(t, r.vault.Commit(t.Context(), records.Commit{ID: id, Author: "dinesh", Subject: "# not a comment", Item: "none", Run: runUUID}))

	require.Equal(t, "# not a comment", r.last(t, "%s"))
	require.Equal(t, trailers("dinesh", "none", runUUID), strings.TrimSpace(r.last(t, "%(trailers:only,unfold)")))
}

func TestGit_StderrBeyondTheCapDoesNotFailACall(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not stop this user")
	}
	r := newRig(t)
	var locked []string
	for i := range 1500 {
		folder := filepath.Join(r.dir, fmt.Sprintf("locked-folder-with-a-fairly-long-name-%04d", i))
		require.NoError(t, os.MkdirAll(folder, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "x.md"), []byte("x"), 0o644))
		require.NoError(t, os.Chmod(folder, 0))
		locked = append(locked, folder)
	}
	t.Cleanup(func() {
		for _, folder := range locked {
			_ = os.Chmod(folder, 0o755)
		}
	})

	_, err := r.vault.Sync(t.Context(), "")

	require.NoError(t, err)
}

func TestGit_OutputLargerThanTheLimitFailsTheCallInsteadOfBeingReadHalfWay(t *testing.T) {
	r := newRig(t)
	require.NoError(t, r.vault.Close())
	g := gitFor(t)
	g.OutputLimit = 120
	r.vault = openAt(t, r.dir, g)
	for i := range 20 {
		r.writeFile(t, fmt.Sprintf("a-file-with-a-long-enough-name-%02d.md", i), "x\n")
	}
	before := r.commitCount(t)

	_, err := r.vault.Sync(t.Context(), "")

	require.ErrorContains(t, err, "larger than the engine reads")
	require.Equal(t, before, r.commitCount(t))
}

func TestGit_ASyncWhoseKnownHeadWasRewrittenAwayAsksForARescanInsteadOfFailingForever(t *testing.T) {
	r := newRig(t)
	r.writeNote(t, "Forget me")
	known := r.head(t)
	r.git(t, "reset", "-q", "--hard", "HEAD~1")
	r.git(t, "reflog", "expire", "--expire=now", "--all")
	r.git(t, "gc", "-q", "--prune=now")

	changes, err := r.vault.Sync(t.Context(), known)

	require.NoError(t, err)
	require.True(t, changes.Rescan)
	require.Equal(t, r.head(t), changes.Head)
	require.Empty(t, changes.Paths)
	again, err := r.vault.Sync(t.Context(), changes.Head)
	require.NoError(t, err)
	require.False(t, again.Rescan)
}

func TestGit_LogReadsEveryFieldOfEveryCommitWhateverTheAuthorNameHolds(t *testing.T) {
	r := newRig(t)
	note := r.writeNote(t, "History")
	path := note.ID + ".md"
	for i, author := range []string{"Evil\x1f0\x1fforged", "Two\nLines"} {
		r.writeFile(t, path, fmt.Sprintf("edit %d\n", i))
		r.git(t, "add", "-A")
		cmd := exec.Command("git", "-C", r.dir, "-c", "core.hooksPath=/dev/null", "commit", "-q", "-m", fmt.Sprintf("plugin edit %d", i))
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+author, "GIT_AUTHOR_EMAIL=e@x", "GIT_COMMITTER_NAME=c", "GIT_COMMITTER_EMAIL=c@x", "GIT_CONFIG_GLOBAL=/dev/null")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	revisions, err := r.vault.Log(t.Context(), path, 10)

	require.NoError(t, err)
	require.Len(t, revisions, 3)
	require.Equal(t, "plugin edit 1", revisions[0].Subject)
	require.Equal(t, "plugin edit 0", revisions[1].Subject)
	require.Contains(t, revisions[1].Author, "forged")
	require.Equal(t, "note: History", revisions[2].Subject)
	require.Equal(t, "dinesh", revisions[2].Author)
}

func TestChangedPaths_ListsOnlyPathsThatStillExistAndSkipsTheSourceOfARenameOrCopy(t *testing.T) {
	out := "R  new name.md\x00old name.md\x00 M plain.md\x00?? :(top)odd.md\x00C  copy.md\x00source.md\x00D  staged gone.md\x00 D unstaged gone.md\x00A  last.md\x00"

	got := vaultfs.ChangedPaths([]byte(out))

	require.Equal(t, []string{"new name.md", "plain.md", ":(top)odd.md", "copy.md", "unstaged gone.md", "last.md"}, got)
}
