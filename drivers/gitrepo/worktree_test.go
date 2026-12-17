package gitrepo_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

type ownerSnapshot struct {
	head    string
	main    string
	index   []byte
	content map[string]string
}

func (f fixture) ownerState(t *testing.T) ownerSnapshot {
	t.Helper()
	index, err := os.ReadFile(filepath.Join(f.source, ".git", "index"))
	require.NoError(t, err)
	content := map[string]string{}
	require.NoError(t, filepath.WalkDir(f.source, func(path string, entry os.DirEntry, err error) error {
		require.NoError(t, err)
		rel, err := filepath.Rel(f.source, path)
		require.NoError(t, err)
		if entry.IsDir() && (rel == ".git" || rel == ".scv") {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			content[rel] = "dir"
			return nil
		}
		body, err := os.ReadFile(path)
		require.NoError(t, err)
		content[rel] = string(body)
		return nil
	}))
	return ownerSnapshot{
		head:    gitIn(t, f.source, "symbolic-ref", "HEAD"),
		main:    gitIn(t, f.source, "rev-parse", "refs/heads/main"),
		index:   index,
		content: content,
	}
}

func worktreeList(t *testing.T, root string) string {
	t.Helper()
	return gitIn(t, root, "worktree", "list", "--porcelain")
}

func excludeLines(t *testing.T, f fixture) []string {
	t.Helper()
	return strings.Split(readFile(t, filepath.Join(f.source, ".git", "info", "exclude")), "\n")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func TestOpenWorktree_MakesTheTaskWorktreeInTheOwnersRepositoryOnTheTaskBranchAtTheBase(t *testing.T) {
	f := newFixture(t)

	wt := f.prepare(t)

	require.Equal(t, f.repository(t).TaskWorktree(taskIDOf(t, taskUID)), wt.Root)
	require.Equal(t, "scv/"+taskUID, gitIn(t, wt.Root, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Equal(t, wt.Base.String(), gitIn(t, wt.Root, "rev-parse", "HEAD"))
	require.Equal(t, wt.Base.String(), gitIn(t, f.source, "rev-parse", "refs/heads/scv/"+taskUID))
	require.FileExists(t, filepath.Join(wt.Root, "src", "x.go"))
	require.Contains(t, worktreeList(t, f.source), "branch refs/heads/scv/"+taskUID)
	require.Empty(t, gitIn(t, f.source, "status", "--porcelain"), ".scv is hidden from the owner's git")
}

func TestOpenWorktree_WritesTheExcludeLineOnceWhateverTheNumberOfWorktrees(t *testing.T) {
	f := newFixture(t)

	f.prepare(t)
	f.open(t, taskAUID, f.mainBase(t))
	f.open(t, taskUID, f.mainBase(t))

	require.Equal(t, 1, strings.Count(readFile(t, filepath.Join(f.source, ".git", "info", "exclude")), "/.scv/\n"))
}

func TestOpenWorktree_KeepsWhatTheExcludeFileAlreadyHolds(t *testing.T) {
	f := newFixture(t)
	exclude := filepath.Join(f.source, ".git", "info", "exclude")
	require.NoError(t, os.MkdirAll(filepath.Dir(exclude), 0o755))
	require.NoError(t, os.WriteFile(exclude, []byte("*.swp"), 0o644))

	f.prepare(t)

	require.Equal(t, "*.swp\n/.scv/\n**/.claude/settings.local.json\n", readFile(t, exclude))
}

func TestOpenWorktree_AddsItsExcludeLineToTheExcludeFileWithoutRewritingIt(t *testing.T) {
	f := newFixture(t)
	exclude := filepath.Join(f.source, ".git", "info", "exclude")
	require.NoError(t, os.MkdirAll(filepath.Dir(exclude), 0o755))
	require.NoError(t, os.WriteFile(exclude, []byte("*.swp\n"), 0o644))
	held, err := os.Open(exclude)
	require.NoError(t, err)
	defer held.Close()
	before, err := held.Stat()
	require.NoError(t, err)

	f.prepare(t)

	after, err := os.Stat(exclude)
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "the owner's exclude file is the same file, appended to, not replaced")
	require.Equal(t, "*.swp\n/.scv/\n**/.claude/settings.local.json\n", readFile(t, exclude))
}

func TestOpenWorktree_AProjectInASubfolderHidesItsWorkFolderFromTheOwnersGit(t *testing.T) {
	f := newFixture(t)
	repository, err := domain.ParseRepository(filepath.Join(f.source, "src"))
	require.NoError(t, err)
	id := taskIDOf(t, taskUID)

	require.NoError(t, f.git.OpenWorktree(t.Context(), gitrepo.WorktreeRequest{Repository: repository, Path: repository.TaskWorktree(id), Branch: id.Branch(), Base: f.mainBase(t)}))

	require.DirExists(t, filepath.Join(f.source, "src", ".scv", "worktrees", taskUID))
	require.Empty(t, gitIn(t, f.source, "status", "--porcelain", "--untracked-files=all"), "the owner's status shows no .scv")
	require.Contains(t, excludeLines(t, f), "/src/.scv/")
	require.NotContains(t, excludeLines(t, f), "/.scv/", "the top of the repository gets no line it does not need")
}

func TestOpenWorktree_ASubfolderWithPatternCharactersInItsNameIsExcludedLiterally(t *testing.T) {
	f := newFixture(t)
	odd := filepath.Join(f.source, "a[b]*")
	require.NoError(t, os.MkdirAll(odd, 0o755))
	write(t, odd, "keep.txt", "x\n")
	write(t, f.source, "a[b]x/keep.txt", "y\n")
	commitAll(t, f.source, "odd folders")
	repository, err := domain.ParseRepository(odd)
	require.NoError(t, err)
	id := taskIDOf(t, taskUID)

	require.NoError(t, f.git.OpenWorktree(t.Context(), gitrepo.WorktreeRequest{Repository: repository, Path: repository.TaskWorktree(id), Branch: id.Branch(), Base: f.mainBase(t)}))
	write(t, f.source, "a[b]x/.scv/stray.txt", "not the work folder\n")

	require.Equal(t, []string{"?? a[b]x/.scv/"}, strings.Split(gitIn(t, f.source, "status", "--porcelain"), "\n"), "only the project's own .scv is hidden")
}

func TestOpenWorktree_ReusesAnExistingWorktreeOnTheSameBranchAndKeepsItsWork(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	commitAll(t, wt.Root, "work")
	write(t, wt.Root, "loose.txt", "uncommitted\n")
	head := gitIn(t, wt.Root, "rev-parse", "HEAD")

	require.NoError(t, f.git.OpenWorktree(t.Context(), f.openRequest(t, taskUID, wt.Base)))

	require.Equal(t, head, gitIn(t, wt.Root, "rev-parse", "HEAD"))
	require.FileExists(t, filepath.Join(wt.Root, "loose.txt"))
	require.Equal(t, 1, strings.Count(worktreeList(t, f.source), "branch refs/heads/scv/"+taskUID))
}

func TestOpenWorktree_AnExistingBranchWithNoWorktreeIsReattachedAtItsTip(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	commitAll(t, wt.Root, "work")
	tip := gitIn(t, wt.Root, "rev-parse", "HEAD")
	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)
	require.NoDirExists(t, wt.Root)

	again := f.open(t, taskUID, wt.Base)

	require.Equal(t, wt.Root, again.Root)
	require.Equal(t, tip, gitIn(t, again.Root, "rev-parse", "HEAD"), "the branch kept the commit, the worktree is cut from it")
	require.FileExists(t, filepath.Join(again.Root, "src", "new.go"))
}

func TestOpenWorktree_AFolderThatIsNotAWorktreeIsMovedAsideAndNeverDeleted(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	path := repository.TaskWorktree(taskIDOf(t, taskUID))
	write(t, path, "mine.txt", "someone's file\n")

	wt := f.prepare(t)

	require.Equal(t, path, wt.Root)
	require.NoFileExists(t, filepath.Join(wt.Root, "mine.txt"))
	require.FileExists(t, filepath.Join(wt.Root, "src", "x.go"))
	aside, err := filepath.Glob(filepath.Join(repository.Work(), "aside", filepath.Base(path)+"-*", "mine.txt"))
	require.NoError(t, err)
	require.Len(t, aside, 1)
	require.Equal(t, "someone's file\n", readFile(t, aside[0]))
}

func TestOpenWorktree_AListedWorktreeWhoseFolderWasDeletedIsMadeAgain(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	require.NoError(t, os.RemoveAll(wt.Root))

	again := f.open(t, taskUID, wt.Base)

	require.FileExists(t, filepath.Join(again.Root, "src", "x.go"))
	require.Equal(t, 1, strings.Count(worktreeList(t, f.source), "branch refs/heads/scv/"+taskUID))
}

func TestOpenWorktree_LeavesTheOwnersBranchHeadIndexAndWorkingTreeUntouched(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, "README.md", "hello, edited and not committed\n")
	write(t, f.source, "notes.txt", "untracked\n")
	gitIn(t, f.source, "add", "src/x.go")
	before := f.ownerState(t)

	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	commitAll(t, wt.Root, "work")
	f.open(t, taskAUID, wt.Base)

	require.Equal(t, before, f.ownerState(t))
}

func TestOpenWorktree_ACheckoutHookOfTheOwnersRepositoryDoesNotRun(t *testing.T) {
	f := newFixture(t)
	marker := filepath.Join(t.TempDir(), "ran")
	hooks := filepath.Join(f.source, ".git", "hooks")
	require.NoError(t, os.MkdirAll(hooks, 0o755))
	for _, name := range []string{"post-checkout", "reference-transaction", "post-index-change"} {
		require.NoError(t, os.WriteFile(filepath.Join(hooks, name), []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755))
	}

	f.prepare(t)

	require.NoFileExists(t, marker)
}

func TestOpenWorktree_RefusesAFolderThatIsNotAnEngineWorktreeFolder(t *testing.T) {
	f := newFixture(t)
	req := f.openRequest(t, taskUID, f.mainBase(t))
	for _, path := range []string{filepath.Join(t.TempDir(), "elsewhere"), f.source, filepath.Join(f.source, ".scv", "worktrees", "..", "escape"), "relative/path"} {
		req.Path = path

		require.Error(t, f.git.OpenWorktree(t.Context(), req), path)
	}
	require.NoDirExists(t, filepath.Join(f.source, ".scv", "escape"))
}

func TestOpenWorktree_AWorktreeThatIsOnAnotherBranchIsNotTakenOverForThisOne(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	req := f.openRequest(t, taskAUID, wt.Base)
	req.Path = wt.Root

	require.Error(t, f.git.OpenWorktree(t.Context(), req))

	require.Equal(t, "scv/"+taskUID, gitIn(t, wt.Root, "rev-parse", "--abbrev-ref", "HEAD"))
}

func TestCloseWorktree_ACleanWorktreeIsRemovedAndKeepsNothing(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)

	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: domain.KeptRef(taskID(t))})

	require.NoError(t, err)
	require.False(t, kept)
	require.NoDirExists(t, wt.Root)
	require.NotContains(t, worktreeList(t, f.source), wt.Root)
	require.Empty(t, gitIn(t, f.source, "for-each-ref", "refs/scv/kept"))
	require.Equal(t, wt.Base.String(), gitIn(t, f.source, "rev-parse", "refs/heads/scv/"+taskUID), "the branch stays")
}

func TestCloseWorktree_ADirtyWorktreeKeepsItsUncommittedWorkOnTheRefOnTopOfHead(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/committed.go", "package c\n")
	commitAll(t, wt.Root, "committed")
	head := gitIn(t, wt.Root, "rev-parse", "HEAD")
	write(t, wt.Root, "README.md", "hello\nchanged\n")
	write(t, wt.Root, "src/loose.go", "package loose\n")
	require.NoError(t, os.Remove(filepath.Join(wt.Root, "src", "gone.go")))
	ref := domain.KeptRef(taskID(t))

	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: ref})

	require.NoError(t, err)
	require.True(t, kept)
	require.NoDirExists(t, wt.Root)
	require.Equal(t, head, gitIn(t, f.source, "rev-parse", ref+"^"), "the kept commit sits on HEAD")
	require.Equal(t, "hello\nchanged", gitIn(t, f.source, "show", ref+":README.md"))
	require.Equal(t, "package loose", gitIn(t, f.source, "show", ref+":src/loose.go"))
	require.Equal(t, "package c", gitIn(t, f.source, "show", ref+":src/committed.go"))
	require.NotContains(t, gitIn(t, f.source, "ls-tree", "-r", "--name-only", ref), "src/gone.go")
	require.Equal(t, head, gitIn(t, f.source, "rev-parse", "refs/heads/scv/"+taskUID), "the branch did not take the uncommitted work")
}

func TestCloseWorktree_AlwaysKeepsHeadEvenWhenTheWorktreeIsClean(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	write(t, wt.Root, "src/new.go", "package x\n")
	commitAll(t, wt.Root, "work")
	head := gitIn(t, wt.Root, "rev-parse", "HEAD")
	ref := domain.KeptRef(taskID(t))

	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: ref, Always: true})

	require.NoError(t, err)
	require.True(t, kept)
	require.Equal(t, head, gitIn(t, f.source, "rev-parse", ref+"^"), "the kept commit sits on HEAD")
	require.NoDirExists(t, wt.Root)
}

func TestCloseWorktree_NeverPrunesAnotherWorktreeOfTheOwnerWhoseFolderIsMissing(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	ownerMade := filepath.Join(t.TempDir(), "owners-own")
	gitIn(t, f.source, "worktree", "add", "--quiet", "-b", "owner-side", ownerMade)
	require.NoError(t, os.RemoveAll(ownerMade))
	require.Contains(t, gitIn(t, f.source, "worktree", "list", "--porcelain"), "prunable")

	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{})

	require.NoError(t, err)
	listing := gitIn(t, f.source, "worktree", "list", "--porcelain")
	require.Contains(t, listing, "branch refs/heads/owner-side", "the owner's worktree is still listed, nothing pruned it")
	require.Contains(t, listing, "prunable")
}

func TestCloseWorktree_AListedWorktreeWhoseFolderWasDeletedIsForgottenAndKeepsNothing(t *testing.T) {
	f := newFixture(t)
	wt := f.prepare(t)
	require.NoError(t, os.RemoveAll(wt.Root))

	kept, err := f.git.CloseWorktree(t.Context(), f.repository(t), wt.Root, gitrepo.KeepRule{Ref: domain.KeptRef(taskID(t)), Always: true})

	require.NoError(t, err)
	require.False(t, kept)
	require.NotContains(t, worktreeList(t, f.source), "branch refs/heads/scv/"+taskUID)
	require.Empty(t, gitIn(t, f.source, "for-each-ref", "refs/scv/kept"))
}

func TestCloseWorktree_AFolderThatIsNotListedIsMovedAsideNotDeleted(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	path := repository.TaskWorktree(taskIDOf(t, taskUID))
	write(t, path, "mine.txt", "someone's file\n")

	kept, err := f.git.CloseWorktree(t.Context(), repository, path, gitrepo.KeepRule{})

	require.NoError(t, err)
	require.False(t, kept)
	require.NoDirExists(t, path)
	aside, err := filepath.Glob(filepath.Join(repository.Work(), "aside", filepath.Base(path)+"-*", "mine.txt"))
	require.NoError(t, err)
	require.Len(t, aside, 1)
}

func TestCloseWorktree_RefusesAFolderThatIsNotAnEngineWorktreeFolder(t *testing.T) {
	f := newFixture(t)
	elsewhere := t.TempDir()

	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), elsewhere, gitrepo.KeepRule{})

	require.Error(t, err)
	require.DirExists(t, elsewhere)
}

func TestOpenWorktree_ClaudeCodesLocalSettingsInAWorktreeNeverReachACommit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := newFixture(t)
	wt := f.prepare(t)
	f.open(t, taskAUID, f.mainBase(t))
	settings := `{"permissions":{"allow":["Bash(touch a.txt)"]}}` + "\n"
	write(t, wt.Root, ".claude/settings.local.json", settings)
	write(t, wt.Root, "src/.claude/settings.local.json", settings)
	write(t, f.source, ".claude/settings.local.json", settings)

	gitIn(t, wt.Root, "add", "-A")
	require.Empty(t, gitIn(t, wt.Root, "status", "--porcelain", "--untracked-files=all"), "git add -A takes none of them")
	require.Empty(t, gitIn(t, f.source, "status", "--porcelain", "--untracked-files=all"), "nor do they show in the owner's checkout")
	require.Equal(t, 1, strings.Count(readFile(t, filepath.Join(f.source, ".git", "info", "exclude")), "**/.claude/settings.local.json\n"))
}

func TestLookAndUnlook_MakeADetachedWorktreeAtTheCommitAndRemoveIt(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	base := f.mainBase(t)

	dir, err := f.git.Look(t.Context(), repository, "review-a-1", base)
	require.NoError(t, err)

	require.Equal(t, repository.Look("review-a-1"), dir)
	require.Equal(t, base.String(), gitIn(t, dir, "rev-parse", "HEAD"))
	require.Equal(t, "HEAD", gitIn(t, dir, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Equal(t, "main", gitIn(t, f.source, "rev-parse", "--abbrev-ref", "HEAD"))
	require.NoError(t, f.git.Unlook(t.Context(), repository, dir))
	require.NoDirExists(t, dir)
	require.NotContains(t, worktreeList(t, f.source), dir)
}

func TestEngineWorktreesAndBranches_ListOnlyWhatTheEngineMade(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	wt := f.prepare(t)
	look, err := f.git.Look(t.Context(), repository, "review-a-1", f.mainBase(t))
	require.NoError(t, err)
	gitIn(t, f.source, "worktree", "add", "--quiet", "-b", "owner-side", filepath.Join(t.TempDir(), "owners-own"))
	unlisted := repository.Look("stray")
	write(t, unlisted, "x.txt", "x\n")
	_, err = f.git.OpenGoalBranch(t.Context(), mustGoal(t).Branch(), repository, f.mainBase(t))
	require.NoError(t, err)

	found, err := f.git.EngineWorktrees(t.Context(), repository)
	require.NoError(t, err)
	branches, err := f.git.Branches(t.Context(), repository)
	require.NoError(t, err)

	require.ElementsMatch(t, []string{wt.Root, look, unlisted}, found)
	names := make([]string, len(branches))
	for i, b := range branches {
		names[i] = b.String()
	}
	slices.Sort(names)
	require.Equal(t, []string{"scv/" + taskUID, mustGoal(t).Branch().String()}, names, "owner-side and main are not the engine's")
}

func TestDeleteBranch_RemovesABranchAndIsQuietWhenItIsAlreadyGone(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	wt := f.prepare(t)
	_, err := f.git.CloseWorktree(t.Context(), repository, wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)

	require.NoError(t, f.git.DeleteBranch(t.Context(), repository, f.branch(t)))
	require.NoError(t, f.git.DeleteBranch(t.Context(), repository, f.branch(t)))

	branches, err := f.git.Branches(t.Context(), repository)
	require.NoError(t, err)
	require.Empty(t, branches)
	require.Equal(t, f.mainBase(t).String(), gitIn(t, f.source, "rev-parse", "main"))
}

func TestOpenGoalBranch_MakesTheBranchAtTheRootBaseOnceWhateverTheNumberOfConcurrentCalls(t *testing.T) {
	f := newFixture(t)
	goal, repository, base := f.goal(t)
	roots := make(chan string, 6)
	errs := make(chan error, 6)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			root, err := f.git.OpenGoalBranch(t.Context(), goal.Branch(), repository, base)
			roots <- root
			errs <- err
		})
	}
	wg.Wait()
	close(roots)
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	for root := range roots {
		require.Equal(t, f.source, root)
	}
	branches, err := f.git.Branches(t.Context(), repository)
	require.NoError(t, err)
	require.Equal(t, []domain.Branch{goal.Branch()}, branches)
	require.Equal(t, base, f.tip(t, f.source, goal).Commit())
	require.Equal(t, "main", gitIn(t, f.source, "rev-parse", "--abbrev-ref", "HEAD"))
	require.NoDirExists(t, repository.GoalWorktree(goal), "the branch needs no folder")
}

func TestAdvance_RefusesWhileTheGoalBranchIsCheckedOutAnywhereAndMovesItOnceItIsNot(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	merge, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, a, taskAUID))
	require.NoError(t, err)
	viewing := filepath.Join(t.TempDir(), "owner-view")
	gitIn(t, f.source, "worktree", "add", "--quiet", viewing, goal.Branch().String())

	asked := f.git.CanAdvance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit())
	err = f.git.Advance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit())

	require.ErrorIs(t, asked, integrate.ErrBranchCheckedOut, "the refusal is known before anything moves")
	require.ErrorIs(t, err, integrate.ErrBranchCheckedOut)
	require.ErrorContains(t, err, filepath.Base(viewing))
	require.Equal(t, base, f.tip(t, root, goal).Commit(), "the goal branch did not move")

	gitIn(t, f.source, "worktree", "remove", "--force", viewing)

	require.NoError(t, f.git.CanAdvance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit()))
	require.Equal(t, base, f.tip(t, root, goal).Commit(), "asking moves nothing")
	require.NoError(t, f.git.Advance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit()))
	require.Error(t, f.git.CanAdvance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit()), "a stale tip is known before anything moves")
	require.Equal(t, merge.Merged, f.tip(t, root, goal))
	require.Error(t, f.git.Advance(t.Context(), root, goal.Branch(), base, merge.Merged.Commit()), "the tip is not where the caller thought it was")
}

func TestMerge_TakesATaskBranchThatOnlyExistsInTheRepositoryAndNeverFetches(t *testing.T) {
	record := recordGitInvocations(t)
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	req := f.mergeRequest(t, root, a, taskAUID)
	_, err := f.git.CloseWorktree(t.Context(), f.repository(t), a.Root, gitrepo.KeepRule{})
	require.NoError(t, err)
	require.NoDirExists(t, a.Root)

	res, err := f.tryMerge(t, req)

	require.NoError(t, err)
	require.False(t, res.Conflicted())
	require.Contains(t, gitIn(t, root, "ls-tree", "-r", "--name-only", f.tip(t, root, goal).Commit().String()), "src/a.go")
	for line := range strings.SplitSeq(strings.TrimSpace(readFile(t, record)), "\n") {
		require.NotContains(t, strings.Fields(line), "fetch", line)
	}
}

func TestMerge_NeverTouchesTheOwnersWorkingTreeIndexOrBranch(t *testing.T) {
	f := newFixture(t)
	write(t, f.source, "README.md", "hello, edited and not committed\n")
	gitIn(t, f.source, "add", "README.md")
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	before := f.ownerState(t)

	res := f.merge(t, root, a, taskAUID)

	require.False(t, res.Conflicted())
	require.Equal(t, before, f.ownerState(t))
	require.Equal(t, res.Merged, f.tip(t, root, goal))
}

func TestKeepBranch_PointsAnEngineRefAtTheBranchTipAndTouchesNothingElse(t *testing.T) {
	f := newFixture(t)
	repository := f.repository(t)
	main := f.mainBase(t).String()
	wt := f.prepare(t)
	require.NoError(t, os.WriteFile(filepath.Join(wt.Root, "report.md"), []byte("the report\n"), 0o644))
	commitAll(t, wt.Root, "report")
	tip := gitIn(t, wt.Root, "rev-parse", "HEAD")
	require.NotEqual(t, main, tip)
	_, err := f.git.CloseWorktree(t.Context(), repository, wt.Root, gitrepo.KeepRule{})
	require.NoError(t, err)

	require.NoError(t, f.git.KeepBranch(t.Context(), repository, f.branch(t), "refs/scv/reports/"+taskUID))
	require.Error(t, f.git.KeepBranch(t.Context(), repository, f.branch(t), "refs/heads/main"), "only an engine ref is ever written")
	require.NoError(t, f.git.DeleteBranch(t.Context(), repository, f.branch(t)))
	require.NoError(t, f.git.KeepBranch(t.Context(), repository, f.branch(t), "refs/scv/reports/"+taskUID), "a branch already gone changes nothing")

	require.Equal(t, tip, gitIn(t, f.source, "rev-parse", "refs/scv/reports/"+taskUID))
	require.Equal(t, main, gitIn(t, f.source, "rev-parse", "main"))
}
