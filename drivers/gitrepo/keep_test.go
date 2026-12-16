package gitrepo_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
)

func refAt(t *testing.T, dir, ref string) string {
	t.Helper()
	cmd := gittest.Command(t.Context(), "rev-parse", "--verify", "--quiet", ref)
	cmd.Dir = dir
	out, _ := cmd.Output()
	return string(out)
}

func (f fixture) keepWork(t *testing.T, file string) string {
	t.Helper()
	wt := f.prepare(t)
	write(t, wt.Root, file, "package src\n")
	commitAll(t, wt.Root, "work on "+file)
	head := gitIn(t, wt.Root, "rev-parse", "HEAD")
	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: domain.KeptRef(taskID(t)), Always: true})
	require.NoError(t, err)
	require.True(t, kept)
	return head
}

func TestCloseWorktree_ASecondKeepOfOtherWorkGetsANumberedRefAndTheFirstIsNeverOverwritten(t *testing.T) {
	f := newFixture(t)
	ref := domain.KeptRef(taskID(t))

	first := f.keepWork(t, "src/a.go")
	second := f.keepWork(t, "src/b.go")
	third := f.keepWork(t, "src/c.go")

	require.Equal(t, first+"\n", refAt(t, f.source, ref+"^"))
	require.Equal(t, second+"\n", refAt(t, f.source, ref+"-2^"))
	require.Equal(t, third+"\n", refAt(t, f.source, ref+"-3^"))
	require.Empty(t, refAt(t, f.source, ref+"-4"))
}

func commitAt(t *testing.T, root string, when time.Time) string {
	t.Helper()
	gitIn(t, root, "add", "-A")
	cmd := gittest.Command(t.Context(), "commit", "--quiet", "-m", "old work")
	cmd.Dir = root
	stamp := when.Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+stamp, "GIT_COMMITTER_DATE="+stamp)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return gitIn(t, root, "rev-parse", "HEAD")
}

func (f fixture) requireStamped(t *testing.T, ref, over string) {
	t.Helper()
	require.Equal(t, over, gitIn(t, f.source, "log", "-1", "--format=%P", ref), "one parent, the work that was kept")
	require.Equal(t, gitIn(t, f.source, "rev-parse", over+"^{tree}"), gitIn(t, f.source, "rev-parse", ref+"^{tree}"), "the same files, byte for byte")
	refs, err := f.git.KeptRefs(t.Context(), f.repository(t))
	require.NoError(t, err)
	i := slices.IndexFunc(refs, func(r gitrepo.KeptRef) bool { return r.Name == ref })
	require.GreaterOrEqual(t, i, 0)
	require.WithinDuration(t, time.Now(), refs[i].Committed, time.Hour, "the kept commit carries the time it was kept, not the age of the work")
}

func TestCloseWorktree_KeepingACleanWorktreeWithOldWorkStampsTheKeepTimeOnACommitWithTheSameFiles(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/a.go", "package src\n")
	head := commitAt(t, wt.Root, time.Now().Add(-60*24*time.Hour))
	ref := domain.KeptRef(taskID(t))

	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: ref, Always: true})

	require.NoError(t, err)
	require.True(t, kept)
	f.requireStamped(t, ref, head)
	require.Equal(t, head, gitIn(t, f.source, "rev-parse", f.branch(t).String()), "the branch did not move")
}

func TestKeepBranch_StampsAKeptRefWithTheKeepTimeButPointsAReportRefAtTheTipItself(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	wt := f.prepare(t)
	write(t, wt.Root, "report.md", "the report\n")
	tip := commitAt(t, wt.Root, time.Now().Add(-60*24*time.Hour))
	_, err := f.git.CloseWorktree(t.Context(), repository, wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)
	kept, report := domain.KeptRef(taskID(t)), domain.ReportRef(taskID(t))

	require.NoError(t, f.git.KeepBranch(t.Context(), repository, f.branch(t), kept))
	require.NoError(t, f.git.KeepBranch(t.Context(), repository, f.branch(t), report))

	f.requireStamped(t, kept, tip)
	require.Equal(t, tip, gitIn(t, f.source, "rev-parse", report))
}

func TestCloseWorktree_KeepingTheSameCommitAgainMakesNoSecondRef(t *testing.T) {
	f := newFixture(t)
	ref := domain.KeptRef(taskID(t))
	f.keepWork(t, "src/a.go")
	stamped := refAt(t, f.source, ref)
	wt := f.prepare(t)

	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: ref, Always: true})
	require.NoError(t, err)
	require.NoError(t, f.git.KeepBranch(t.Context(), f.repository(t), f.branch(t), ref))

	require.Equal(t, stamped, refAt(t, f.source, ref))
	require.Empty(t, refAt(t, f.source, ref+"-2"))
}

func TestCloseWorktree_AKeptRefThatIsASymbolicLinkToABranchIsNeverFollowed(t *testing.T) {
	f := newFixture(t)
	ref := domain.KeptRef(taskID(t))
	gitIn(t, f.source, "symbolic-ref", ref, "refs/heads/planted")

	head := f.keepWork(t, "src/a.go")

	require.Empty(t, refAt(t, f.source, "refs/heads/planted"), "no branch was made through the link")
	require.Equal(t, head+"\n", refAt(t, f.source, ref+"-2^"))
}

func lockFor(t *testing.T, path string, held time.Duration) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, nil, 0o644))
	released := make(chan struct{})
	go func() {
		defer close(released)
		time.Sleep(held)
		_ = os.Remove(path)
	}()
	t.Cleanup(func() { <-released })
}

func TestDeleteBranch_ABranchLockedForAMomentByAnotherGitIsDeletedOnARetry(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)
	lockFor(t, filepath.Join(f.source, ".git", "refs", "heads", "scv", taskUID+".lock"), 400*time.Millisecond)

	require.NoError(t, f.git.DeleteBranch(t.Context(), f.repository(t), f.branch(t)))

	require.Empty(t, refAt(t, f.source, "refs/heads/scv/"+taskUID))
}

func TestKeepBranch_ARefLockedForAMomentByAnotherGitIsWrittenUnderItsOwnNameOnARetry(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)
	report := domain.ReportRef(taskID(t))
	lockFor(t, filepath.Join(f.source, ".git", filepath.FromSlash(report)+".lock"), 400*time.Millisecond)

	require.NoError(t, f.git.KeepBranch(t.Context(), f.repository(t), f.branch(t), report))

	require.Equal(t, wt.Base.String()+"\n", refAt(t, f.source, report))
	require.Empty(t, refAt(t, f.source, report+"-2"))
}

func TestKeptRefs_ListsEachKeptRefWithItsCommitAndDropKeptRemovesOnlyThatOne(t *testing.T) {
	f := newFixture(t)
	ref := domain.KeptRef(taskID(t))
	first := f.keepWork(t, "src/a.go")
	second := f.keepWork(t, "src/b.go")

	refs, err := f.git.KeptRefs(t.Context(), f.repository(t))

	require.NoError(t, err)
	require.Len(t, refs, 2)
	require.Equal(t, ref, refs[0].Name)
	require.Equal(t, refAt(t, f.source, ref), refs[0].Commit.String()+"\n")
	require.Equal(t, first+"\n", refAt(t, f.source, ref+"^"))
	require.WithinDuration(t, time.Now(), refs[0].Committed, time.Hour)
	require.NoError(t, f.git.DropKept(t.Context(), f.repository(t), refs[0].Name, refs[0].Commit))
	require.Empty(t, refAt(t, f.source, ref))
	require.Error(t, f.git.DropKept(t.Context(), f.repository(t), "refs/heads/main", refs[1].Commit), "only a kept ref is ever dropped")
	require.Error(t, f.git.DropKept(t.Context(), f.repository(t), ref+"-2", refs[0].Commit), "a ref that moved since it was listed stays")
	require.Equal(t, second+"\n", refAt(t, f.source, ref+"-2^"))
}

func TestClearAside_RemovesOnlyWhatWasMovedAsideBeforeTheCutoff(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	aside := filepath.Join(repository.Work(), "aside")
	cutoff := time.Now().Add(-domain.KeptFor)
	old := fmt.Sprintf("x-%d", cutoff.Add(-time.Hour).UnixNano())
	recent := fmt.Sprintf("y-%d", cutoff.Add(time.Hour).UnixNano())
	for _, name := range []string{old, recent, "not-a-stamp"} {
		write(t, filepath.Join(aside, name), "mine.txt", "someone's file\n")
	}

	require.NoError(t, gitrepo.ClearAside(repository, cutoff))

	require.NoDirExists(t, filepath.Join(aside, old))
	require.DirExists(t, filepath.Join(aside, recent))
	require.DirExists(t, filepath.Join(aside, "not-a-stamp"))

	require.NoError(t, gitrepo.ClearAside(repository, time.Now()))
	require.NoDirExists(t, filepath.Join(aside, recent))
	require.DirExists(t, filepath.Join(aside, "not-a-stamp"), "a name with no time in it is never removed")
}
