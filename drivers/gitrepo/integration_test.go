package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	goalUID  = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	taskAUID = "1a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	taskBUID = "2b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	taskCUID = "3c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

var _ integrate.Git = (*gitrepo.Git)(nil)

func (f fixture) goal(t *testing.T) (domain.GoalID, domain.Repository, domain.GitHash) {
	t.Helper()
	id, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	req := f.request(t)
	base, err := f.git.BaseCommit(t.Context(), req.Repository, req.BaseBranch)
	require.NoError(t, err)
	return id, req.Repository, base
}

func (f fixture) integration(t *testing.T) (root string, goal domain.GoalID, base domain.GitHash) {
	t.Helper()
	goal, repository, base := f.goal(t)
	root, err := f.git.OpenGoalBranch(t.Context(), goal.Branch(), repository, base)
	require.NoError(t, err)
	return root, goal, base
}

func (f fixture) goalTask(t *testing.T, uid, integration string, goal domain.GoalID, base domain.GitHash) worktree {
	t.Helper()
	return f.open(t, uid, base)
}

func taskBranch(t *testing.T, uid string) domain.Branch {
	t.Helper()
	id, err := domain.ParseTaskID(uid)
	require.NoError(t, err)
	return id.Branch()
}

func (f fixture) tip(t *testing.T, root string, goal domain.GoalID) domain.Subject {
	t.Helper()
	tip, err := f.git.Tip(t.Context(), root, goal.Branch())
	require.NoError(t, err)
	return tip
}

func (f fixture) mergeRequest(t *testing.T, root string, wt worktree, uid string) integrate.MergeRequest {
	t.Helper()
	branch := taskBranch(t, uid)
	verified, err := domain.ParseGitHash(gitIn(t, wt.Root, "rev-parse", "refs/heads/"+branch.String()))
	require.NoError(t, err)
	goal, _, _ := f.goal(t)
	return integrate.MergeRequest{Root: root, Branch: branch, Onto: f.tip(t, root, goal), Verified: verified, Base: f.bases[uid], Message: "Merge task " + uid}
}

func (f fixture) tryMerge(t *testing.T, req integrate.MergeRequest) (integrate.MergeResult, error) {
	t.Helper()
	res, err := f.git.Merge(t.Context(), req)
	if err != nil || res.Conflicted() || res.Contained {
		return res, err
	}
	goal, _, _ := f.goal(t)
	return res, f.git.Advance(t.Context(), req.Root, goal.Branch(), req.Onto.Commit(), res.Merged.Commit())
}

func (f fixture) merge(t *testing.T, root string, wt worktree, uid string) integrate.MergeResult {
	t.Helper()
	res, err := f.tryMerge(t, f.mergeRequest(t, root, wt, uid))
	require.NoError(t, err)
	return res
}

func TestIntegration_TwoTasksMergeAndATaskCutFromTheTipSeesBothOfThem(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	require.Equal(t, f.source, root, "the goal branch lives in the owner's repository")
	require.Equal(t, "main", gitIn(t, root, "rev-parse", "--abbrev-ref", "HEAD"), "the owner's HEAD stays on their branch")
	require.Equal(t, base.String(), f.tip(t, root, goal).Commit().String())
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	write(t, b.Root, "src/b.go", "package b\n")
	commitAll(t, b.Root, "task b")

	first := f.merge(t, root, a, taskAUID)
	second := f.merge(t, root, b, taskBUID)

	require.False(t, first.Conflicted())
	require.False(t, second.Conflicted())
	tip := f.tip(t, root, goal)
	require.Equal(t, second.Merged, tip)
	require.NotEqual(t, first.Merged, tip)
	tree := gitIn(t, root, "ls-tree", "-r", "--name-only", tip.Commit().String())
	require.Contains(t, tree, "src/a.go")
	require.Contains(t, tree, "src/b.go")
	require.Len(t, strings.Fields(gitIn(t, root, "rev-list", "--parents", "-n1", tip.Commit().String())), 3)
	require.Equal(t, base.String(), gitIn(t, f.source, "rev-parse", "main"), "the owner's branch never moves")

	c := f.goalTask(t, taskCUID, root, goal, tip.Commit())
	require.FileExists(t, filepath.Join(c.Root, "src", "a.go"))
	require.FileExists(t, filepath.Join(c.Root, "src", "b.go"))
	require.Equal(t, tip.Commit().String(), gitIn(t, c.Root, "rev-parse", "HEAD"))
}

func TestIntegration_ATextConflictIsReportedAndLeavesTheTipAndTheFolderAlone(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	write(t, a.Root, "src/x.go", lines(20, "A"))
	commitAll(t, a.Root, "task a")
	write(t, b.Root, "src/x.go", lines(20, "B"))
	write(t, b.Root, "src/other.go", "package other\n")
	commitAll(t, b.Root, "task b")
	first := f.merge(t, root, a, taskAUID)
	before := f.tip(t, root, goal)
	statusBefore := gitIn(t, root, "status", "--porcelain")

	second := f.merge(t, root, b, taskBUID)

	require.True(t, second.Conflicted())
	require.Equal(t, []string{"src/x.go"}, second.Conflicts)
	require.Contains(t, second.Report, "src/x.go")
	require.Zero(t, second.Merged)
	require.Equal(t, before, f.tip(t, root, goal))
	require.Equal(t, first.Merged, before)
	require.Equal(t, statusBefore, gitIn(t, root, "status", "--porcelain"))
	require.NoFileExists(t, filepath.Join(root, ".git", "MERGE_HEAD"))
	require.NotContains(t, gitIn(t, root, "ls-tree", "-r", "--name-only", before.Commit().String()), "src/other.go")
}

func TestMerge_AHugeReportIsCapped(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	for i := range 300 {
		name := "conflict/" + strings.Repeat("d", 40) + "/file-" + strings.Repeat("n", i%5) + string(rune('a'+i%26)) + "-" + strings.Repeat("z", 20) + ".txt"
		write(t, a.Root, name, "A\n")
		write(t, b.Root, name, "B\n")
	}
	commitAll(t, a.Root, "a")
	commitAll(t, b.Root, "b")
	f.merge(t, root, a, taskAUID)

	res := f.merge(t, root, b, taskBUID)

	require.True(t, res.Conflicted())
	require.LessOrEqual(t, len([]rune(res.Report)), 4000)
}

func TestMerge_ATaskAlreadyInTheTipIsANormalSuccessWithTheSameTip(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	merged := f.merge(t, root, a, taskAUID)

	again := f.merge(t, root, a, taskAUID)

	require.False(t, again.Conflicted())
	require.True(t, again.Contained)
	require.Equal(t, merged.Merged, again.Merged)
	require.Equal(t, merged.Merged, f.tip(t, root, goal))
	require.Equal(t, "1", gitIn(t, root, "rev-list", "--count", "--merges", goal.Branch().String()))
}

func TestMerge_ABranchWithNoHistoryInCommonIsRefused(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	gitIn(t, a.Root, "checkout", "--quiet", "--orphan", "fresh")
	write(t, a.Root, "orphan.txt", "o\n")
	commitAll(t, a.Root, "orphan")
	gitIn(t, a.Root, "branch", "-f", taskBranch(t, taskAUID).String())
	before := f.tip(t, root, goal)

	_, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, a, taskAUID))

	require.ErrorIs(t, err, integrate.ErrUnrelatedHistory)
	require.Equal(t, before, f.tip(t, root, goal))
}

func TestMerge_RefusesBranchNamesAndMessagesThatAreNotUsable(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	good := f.mergeRequest(t, root, a, taskAUID)
	withBranch := good
	withBranch.Branch = domain.Branch{}
	_, err := f.git.Merge(t.Context(), withBranch)
	require.Error(t, err, "zero value branch")
	for _, name := range []string{strings.Repeat("a", 201), "-x", "a..b", "a b", "a\x00b", "a:b", "x/"} {
		_, err := domain.ParseBranch(name)
		require.Error(t, err, name)
	}
	for _, message := range []string{"", "   ", "a\x00b", strings.Repeat("m", 1001)} {
		bad := good
		bad.Message = message
		_, err := f.git.Merge(t.Context(), bad)
		require.Error(t, err, message)
	}
	relative := good
	relative.Root = "relative"
	_, err = f.git.Merge(t.Context(), relative)
	require.Error(t, err)
	noTip := good
	noTip.Onto = domain.Subject{}
	_, err = f.git.Merge(t.Context(), noTip)
	require.Error(t, err)
}

func TestMerge_HostileHooksAndFsmonitorInTheOwnersRepositoryRunNothing(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	markers := t.TempDir()
	hostile := filepath.Join(t.TempDir(), "hooks")
	require.NoError(t, os.MkdirAll(hostile, 0o755))
	plant := func(dir string) {
		for _, name := range []string{"reference-transaction", "post-merge", "pre-merge-commit", "post-checkout", "post-commit", "pre-push", "update", "pre-receive", "post-update"} {
			script := "#!/bin/sh\ntouch " + filepath.Join(markers, name) + "\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755))
		}
	}
	require.NoError(t, os.MkdirAll(filepath.Join(f.source, ".git", "hooks"), 0o755))
	plant(filepath.Join(f.source, ".git", "hooks"))
	plant(hostile)
	fsmonitor := filepath.Join(t.TempDir(), "fsmonitor.sh")
	require.NoError(t, os.WriteFile(fsmonitor, []byte("#!/bin/sh\ntouch "+filepath.Join(markers, "fsmonitor")+"\n"), 0o755))
	gitIn(t, f.source, "config", "core.hooksPath", hostile)
	gitIn(t, f.source, "config", "core.fsmonitor", fsmonitor)
	write(t, a.Root, "src/more.go", "package more\n")
	commitAll(t, a.Root, "hostile files")
	planted, err := os.ReadDir(markers)
	require.NoError(t, err)
	for _, e := range planted {
		require.NoError(t, os.Remove(filepath.Join(markers, e.Name())))
	}

	res, mergeErr := f.tryMerge(t, f.mergeRequest(t, root, a, taskAUID))
	require.NoError(t, mergeErr)
	require.False(t, res.Conflicted())

	entries, err := os.ReadDir(markers)
	require.NoError(t, err)
	require.Empty(t, entries)
}

func TestOpenGoalBranch_IsIdempotentAndKeepsTheMergedWork(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	merged := f.merge(t, root, a, taskAUID)
	_, repository, _ := f.goal(t)

	again, err := f.git.OpenGoalBranch(t.Context(), goal.Branch(), repository, base)

	require.NoError(t, err)
	require.Equal(t, root, again)
	require.Equal(t, merged.Merged, f.tip(t, root, goal))
}

func TestOpenGoalBranch_ABranchThatNoLongerDescendsFromTheRootBaseIsNotDestroyed(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	alien := gitIn(t, root, "commit-tree", "-m", "alien", base.String()+"^{tree}")
	gitIn(t, root, "update-ref", "refs/heads/"+goal.Branch().String(), alien)

	_, err := f.git.OpenGoalBranch(t.Context(), goal.Branch(), f.repository(t), base)

	require.ErrorIs(t, err, gitrepo.ErrGoalDiverged)
	require.Equal(t, alien, gitIn(t, root, "rev-parse", "refs/heads/"+goal.Branch().String()))
}

func TestOpenGoalBranch_ARemovedRootBaseIsReportedAsSuch(t *testing.T) {
	f := newFixture(t)
	goal, repository, _ := f.goal(t)
	gone, err := domain.ParseGitHash(strings.Repeat("ab", 20))
	require.NoError(t, err)

	_, err = f.git.OpenGoalBranch(t.Context(), goal.Branch(), repository, gone)

	require.ErrorIs(t, err, task.ErrBaseMissing)
	branches, err := f.git.Branches(t.Context(), repository)
	require.NoError(t, err)
	require.Empty(t, branches, "no goal branch was made on a base that is not there")
}

func TestMerge_OnlyTheVerifiedCommitIsMergedAndABranchThatMovedAfterTheChecksIsRefusedWhereverItMoved(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "verified work")
	req := f.mergeRequest(t, root, a, taskAUID)
	write(t, a.Root, ".github/workflows/evil.yml", "on: push\n")
	commitAll(t, a.Root, "after the checks")
	before := f.tip(t, root, goal)

	_, err := f.git.Merge(t.Context(), req)

	require.ErrorIs(t, err, integrate.ErrBranchMoved)
	require.Equal(t, before, f.tip(t, root, goal))
	gitIn(t, a.Root, "reset", "--quiet", "--hard", base.String())

	_, err = f.git.Merge(t.Context(), req)

	require.ErrorIs(t, err, integrate.ErrBranchMoved, "a branch moved back to an ancestor is not the verified commit either")
	require.Equal(t, before, f.tip(t, root, goal))
}

func TestMerge_AnEarlierCommitOfAMovedBranchThatIsAlreadyInTheTipDoesNotPassForTheVerifiedOne(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "first")
	first := f.merge(t, root, a, taskAUID)
	require.False(t, first.Contained)
	write(t, a.Root, "src/a.go", "package a2\n")
	commitAll(t, a.Root, "second")
	verified := f.mergeRequest(t, root, a, taskAUID)
	gitIn(t, a.Root, "reset", "--quiet", "--hard", "HEAD~1")
	before := f.tip(t, root, goal)

	_, err := f.git.Merge(t.Context(), verified)

	require.ErrorIs(t, err, integrate.ErrBranchMoved, "the branch is back at the first commit, which is already in the tip, but the second one was verified")
	require.Equal(t, before, f.tip(t, root, goal))
}

func TestMerge_WritesTheMergeCommitButLeavesTheGoalBranchWhereItWasUntilAdvance(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	req := f.mergeRequest(t, root, a, taskAUID)

	res, err := f.git.Merge(t.Context(), req)

	require.NoError(t, err)
	require.False(t, res.Contained)
	require.Equal(t, base, f.tip(t, root, goal).Commit(), "the branch has not moved")
	require.Equal(t, "commit", gitIn(t, root, "cat-file", "-t", res.Merged.Commit().String()), "the merge commit exists")
	require.Equal(t, []string{req.Onto.Commit().String(), req.Verified.String()}, strings.Fields(gitIn(t, root, "rev-list", "--parents", "-n1", res.Merged.Commit().String()))[1:])
	require.NoError(t, f.git.Advance(t.Context(), root, goal.Branch(), base, res.Merged.Commit()))
	require.Equal(t, res.Merged, f.tip(t, root, goal))
	held, err := f.git.Contains(t.Context(), root, goal.Branch(), req.Verified)
	require.NoError(t, err)
	require.True(t, held)
}

func TestAdvance_IsACompareAndSwapThatRefusesAStaleTipAndACommitThatDoesNotDescend(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	write(t, b.Root, "src/b.go", "package b\n")
	commitAll(t, b.Root, "task b")
	forA, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, a, taskAUID))
	require.NoError(t, err)
	forB, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, b, taskBUID))
	require.NoError(t, err)
	require.NoError(t, f.git.Advance(t.Context(), root, goal.Branch(), base, forA.Merged.Commit()))

	require.Error(t, f.git.Advance(t.Context(), root, goal.Branch(), base, forB.Merged.Commit()), "another merge already moved the tip")
	builtOn, err := f.git.IsAncestor(t.Context(), root, base, forA.Merged.Commit())
	require.NoError(t, err)
	require.True(t, builtOn)
	builtOn, err = f.git.IsAncestor(t.Context(), root, forA.Merged.Commit(), forB.Merged.Commit())
	require.NoError(t, err)
	require.False(t, builtOn)

	require.Equal(t, forA.Merged, f.tip(t, root, goal))
	unrelated := strings.TrimSpace(gitIn(t, root, "commit-tree", "-m", "alien", base.String()+"^{tree}"))
	hash, err := domain.ParseGitHash(unrelated)
	require.NoError(t, err)
	require.Error(t, f.git.Advance(t.Context(), root, goal.Branch(), forA.Merged.Commit(), hash))
	require.Equal(t, forA.Merged, f.tip(t, root, goal))
}

func TestOpenGoalBranch_AGoalBranchThatCannotBeReadIsAnErrorAndTheMergedWorkIsKept(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	merged := f.merge(t, root, a, taskAUID)
	_, repository, _ := f.goal(t)
	branchFile := filepath.Join(root, ".git", "refs", "heads", filepath.FromSlash(goal.Branch().String()))
	require.NoError(t, os.WriteFile(branchFile, []byte(strings.Repeat("ab", 20)+"\n"), 0o644))

	_, err := f.git.OpenGoalBranch(t.Context(), goal.Branch(), repository, base)

	require.Error(t, err)
	require.DirExists(t, root)
	require.NoError(t, os.WriteFile(branchFile, []byte(merged.Merged.Commit().String()+"\n"), 0o644))
	require.Equal(t, merged.Merged, f.tip(t, root, goal), "nothing was rebuilt, the merge commit is still there")
}

func TestChangesAndDiff_AreAgainstTheForkPointSoAGoalTipThatMovedOnShowsNoDeletionsOfOtherTasksWork(t *testing.T) {
	f := newFixture(t)
	root, goal, base := f.integration(t)
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	write(t, a.Root, "src/a.go", "package a\n")
	commitAll(t, a.Root, "task a")
	write(t, b.Root, "src/b.go", "package b\n")
	commitAll(t, b.Root, "task b")
	tip := f.merge(t, root, b, taskBUID).Merged
	head, err := f.git.Head(t.Context(), a.Root, taskBranch(t, taskAUID))
	require.NoError(t, err)

	for _, step := range []struct {
		name  string
		setUp func()
	}{
		{"before the builder merges the tip", func() {}},
		{"after the builder merged the tip", func() {
			gitIn(t, a.Root, "merge", "--quiet", "--no-edit", tip.Commit().String())
			head, err = f.git.Head(t.Context(), a.Root, taskBranch(t, taskAUID))
			require.NoError(t, err)
		}},
	} {
		name := step.name
		step.setUp()

		changes, err := f.git.Changes(t.Context(), a.Root, tip.Commit(), head)
		require.NoError(t, err, name)
		require.Equal(t, []domain.FileChange{{Path: "src/a.go", Kind: domain.ChangeAdded, LinesAdded: 1}}, changes, name)
		diff, err := f.git.Diff(t.Context(), a.Root, tip.Commit(), head)
		require.NoError(t, err, name)
		require.Equal(t, []task.FileStat{{Path: "src/a.go", Kind: domain.ChangeAdded, Added: 1}}, diff.Files, name)
		require.NotContains(t, diff.Text, "src/b.go", name)
	}
}

func (f fixture) ownerAttributes(t *testing.T, attributes string) {
	t.Helper()
	write(t, f.source, ".gitattributes", attributes)
	write(t, f.source, "docs/notes.txt", "one\ntwo\nthree\n")
	gitIn(t, f.source, "add", ".")
	gitIn(t, f.source, "commit", "--quiet", "-m", "attributes")
}

func (f fixture) twoEditsOfTheSameLines(t *testing.T, root string, goal domain.GoalID, base domain.GitHash, extra func(wt worktree)) (worktree, worktree) {
	t.Helper()
	a := f.goalTask(t, taskAUID, root, goal, base)
	b := f.goalTask(t, taskBUID, root, goal, base)
	write(t, a.Root, "docs/notes.txt", "one\nfrom a\ntwo\nthree\n")
	write(t, b.Root, "docs/notes.txt", "one\nfrom b\ntwo\nthree\n")
	extra(a)
	commitAll(t, a.Root, "task a")
	commitAll(t, b.Root, "task b")
	return a, b
}

func TestMerge_TheOwnersMergeAttributesAtTheRootBaseAreHonouredLikeTheBuildersOwnMerge(t *testing.T) {
	f := newFixture(t)
	f.ownerAttributes(t, "*.txt merge=union\n")
	root, goal, base := f.integration(t)
	a, b := f.twoEditsOfTheSameLines(t, root, goal, base, func(worktree) {})
	f.merge(t, root, a, taskAUID)
	req := f.mergeRequest(t, root, b, taskBUID)
	req.Attrs = base

	res, err := f.tryMerge(t, req)

	require.NoError(t, err)
	require.False(t, res.Conflicted(), "merge=union keeps both lines, as it does in the builder's own git merge")
	notes := gitIn(t, root, "show", res.Merged.Commit().String()+":docs/notes.txt")
	require.Contains(t, notes, "from a")
	require.Contains(t, notes, "from b")
}

func TestMerge_WithoutTheRootBaseAttributesTheSameEditsConflict(t *testing.T) {
	f := newFixture(t)
	f.ownerAttributes(t, "*.txt merge=union\n")
	root, goal, base := f.integration(t)
	a, b := f.twoEditsOfTheSameLines(t, root, goal, base, func(worktree) {})
	f.merge(t, root, a, taskAUID)

	res, err := f.git.Merge(t.Context(), f.mergeRequest(t, root, b, taskBUID))

	require.NoError(t, err)
	require.True(t, res.Conflicted())
}

func TestMerge_AttributesAddedByATaskAreNotHonouredAndADriverNameThatNeedsConfigurationRunsNothing(t *testing.T) {
	f := newFixture(t)
	f.ownerAttributes(t, "*.go text\n")
	root, goal, base := f.integration(t)
	markers := t.TempDir()
	a, b := f.twoEditsOfTheSameLines(t, root, goal, base, func(wt worktree) {
		write(t, wt.Root, ".gitattributes", "*.txt merge=evil\n")
		script := filepath.Join(markers, "driver.sh")
		require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch "+filepath.Join(markers, "ran")+"\n"), 0o755))
		gitIn(t, wt.Root, "config", "merge.evil.driver", script+" %O %A %B")
	})
	first := f.merge(t, root, a, taskAUID)
	require.False(t, first.Conflicted())
	req := f.mergeRequest(t, root, b, taskBUID)
	req.Attrs = base

	res, err := f.git.Merge(t.Context(), req)

	require.NoError(t, err)
	require.True(t, res.Conflicted(), "the attributes the first task merged in are not the owner's")
	require.NoFileExists(t, filepath.Join(markers, "ran"))
}

func (f fixture) siblingMergedFirst(t *testing.T) (root string, goal domain.GoalID, base domain.GitHash, builder worktree, tip domain.Subject) {
	t.Helper()
	root, goal, base = f.integration(t)
	sibling := f.goalTask(t, taskAUID, root, goal, base)
	builder = f.goalTask(t, taskBUID, root, goal, base)
	write(t, sibling.Root, "guard.txt", "L1\nL2\nL3-security-check\nL4\nL5\n")
	commitAll(t, sibling.Root, "sibling")
	f.merge(t, root, sibling, taskAUID)
	write(t, builder.Root, "own.txt", "the builder's own work\n")
	commitAll(t, builder.Root, "work")
	return root, goal, base, builder, f.tip(t, root, goal)
}

func mergeTipInto(t *testing.T, builder worktree, tip domain.Subject, resolve func()) {
	t.Helper()
	gitIn(t, builder.Root, "merge", "--no-ff", "--no-commit", tip.Commit().String())
	if resolve != nil {
		resolve()
	}
	commitAll(t, builder.Root, "merge the goal")
}

func TestIntegration_AMergeThatQuietlyDeletesALineOfMergedSiblingWorkIsRefusedBecauseTheEngineWouldMergeFromAnotherForkPointThanTheOneTheDiffWasReadFrom(t *testing.T) {
	f := newFixture(t)
	root, _, base, builder, tip := f.siblingMergedFirst(t)
	mergeTipInto(t, builder, tip, func() { write(t, builder.Root, "guard.txt", "L1\nL2\nL4\nL5\n") })
	req := f.mergeRequest(t, root, builder, taskBUID)
	require.Equal(t, base, req.Base)

	_, err := f.git.Merge(t.Context(), req)

	require.ErrorIs(t, err, integrate.ErrForkMoved)
	require.Equal(t, tip, f.tip(t, root, mustGoal(t)), "nothing moved")
}

func mustGoal(t *testing.T) domain.GoalID {
	t.Helper()
	id, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	return id
}

func TestIntegration_AfterTheBaseMovesToTheGoalTipTheSameBranchIsMergedAndTheDeletionShowsInTheDiffTheGuardReads(t *testing.T) {
	f := newFixture(t)
	root, _, _, builder, tip := f.siblingMergedFirst(t)
	mergeTipInto(t, builder, tip, func() { write(t, builder.Root, "guard.txt", "L1\nL2\nL4\nL5\n") })
	req := f.mergeRequest(t, root, builder, taskBUID)
	req.Base = tip.Commit()
	head, err := domain.ParseSubject(gitIn(t, builder.Root, "rev-parse", "HEAD"), gitIn(t, builder.Root, "rev-parse", "HEAD^{tree}"))
	require.NoError(t, err)

	res, err := f.git.Merge(t.Context(), req)

	require.NoError(t, err)
	require.False(t, res.Conflicted())
	changes, err := f.git.Changes(t.Context(), builder.Root, req.Base, head)
	require.NoError(t, err)
	var seen bool
	for _, c := range changes {
		if c.Path == "guard.txt" {
			seen = true
			require.Equal(t, 1, c.LinesGone, "the deleted line is what the guard and the reviewer now read")
		}
	}
	require.True(t, seen)
}

func TestIntegration_AHonestBuilderThatMergedTheTipItWasToldToMergeIsAcceptedWithTheMovedBase(t *testing.T) {
	f := newFixture(t)
	root, goal, _, builder, tip := f.siblingMergedFirst(t)
	mergeTipInto(t, builder, tip, nil)
	req := f.mergeRequest(t, root, builder, taskBUID)
	req.Base = tip.Commit()

	res, err := f.tryMerge(t, req)

	require.NoError(t, err)
	require.False(t, res.Conflicted())
	tree := gitIn(t, root, "ls-tree", "-r", "--name-only", f.tip(t, root, goal).Commit().String())
	require.Contains(t, tree, "guard.txt")
	require.Contains(t, tree, "own.txt")
}

func TestIntegration_ABuilderThatNeverMergedAnythingKeepsTheBaseItWasCutFromAndTheGoalMovingOnIsNotAProblem(t *testing.T) {
	f := newFixture(t)
	root, goal, _, _, _ := f.siblingMergedFirst(t)
	other := f.goalTask(t, taskCUID, root, goal, f.bases[taskAUID])
	write(t, other.Root, "c.txt", "c\n")
	commitAll(t, other.Root, "c")

	res, err := f.tryMerge(t, f.mergeRequest(t, root, other, taskCUID))

	require.NoError(t, err)
	require.False(t, res.Conflicted())
}

func TestIntegration_ABaseThatSharesNoHistoryWithTheBranchIsRefused(t *testing.T) {
	f := newFixture(t)
	root, _, _, builder, tip := f.siblingMergedFirst(t)
	mergeTipInto(t, builder, tip, nil)
	req := f.mergeRequest(t, root, builder, taskBUID)
	emptyTree := gitIn(t, root, "hash-object", "-t", "tree", "-w", "--stdin")
	unrelated, err := domain.ParseGitHash(gitIn(t, root, "commit-tree", "-m", "unrelated", emptyTree))
	require.NoError(t, err)
	req.Base = unrelated

	_, err = f.git.Merge(t.Context(), req)

	require.ErrorIs(t, err, integrate.ErrForkMoved)
}
