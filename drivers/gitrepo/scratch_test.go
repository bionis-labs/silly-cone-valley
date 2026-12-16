package gitrepo_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
)

func (f fixture) researchRequest(t *testing.T) gitrepo.ResearchRequest {
	t.Helper()
	return gitrepo.ResearchRequest{Repository: f.repository(t), Task: taskIDOf(t, taskUID)}
}

func (f fixture) reportTip(t *testing.T) domain.GitHash {
	t.Helper()
	return mustHash(t, gitIn(t, f.source, "rev-parse", "refs/heads/"+f.branch(t).String()))
}

func (f fixture) fileCommit(t *testing.T) gitrepo.FileCommit {
	t.Helper()
	return gitrepo.FileCommit{
		Root: f.source, Branch: f.branch(t), Parent: f.reportTip(t), Path: domain.ResearchReportFile, Content: "x", Message: "report",
		AuthorName: "Laurie Bream", AuthorEmail: "laurie@scv.local",
	}
}

func (f fixture) commitReport(t *testing.T, content string) (domain.Subject, error) {
	t.Helper()
	c := f.fileCommit(t)
	c.Content = content
	return f.git.CommitFile(t.Context(), c)
}

func (f fixture) prepared(t *testing.T) domain.GitHash {
	t.Helper()
	base, err := f.git.PrepareResearch(t.Context(), f.researchRequest(t))
	require.NoError(t, err)
	return base
}

func TestPrepareResearch_MakesABranchInTheOwnersRepositoryWhoseOnlyCommitIsTheEnginesEmptyOne(t *testing.T) {
	f := newFixture(t)
	mainBefore := gitIn(t, f.source, "rev-parse", "main")

	base := f.prepared(t)

	require.Equal(t, base, f.reportTip(t))
	require.Equal(t, base.String(), gitIn(t, f.source, "rev-list", "refs/heads/"+f.branch(t).String()), "one commit")
	require.Equal(t, "Silly-Cone Valley", gitIn(t, f.source, "log", "-1", "--format=%an", base.String()))
	require.Equal(t, "Silly-Cone Valley", gitIn(t, f.source, "log", "-1", "--format=%cn", base.String()))
	require.Equal(t, "research: start", gitIn(t, f.source, "log", "-1", "--format=%s", base.String()))
	require.Empty(t, gitIn(t, f.source, "ls-tree", "-r", base.String()), "the first commit is empty")
	require.Equal(t, mainBefore, gitIn(t, f.source, "rev-parse", "main"))
	require.Equal(t, "main", gitIn(t, f.source, "rev-parse", "--abbrev-ref", "HEAD"))
	require.Empty(t, gitIn(t, f.source, "status", "--porcelain"), "no worktree and no file in the owner's folder")
	require.NoDirExists(t, f.repository(t).Worktrees())
}

func TestPrepareResearch_ASecondAttemptFindsTheSameBranchAndItsRootCommitAsTheBase(t *testing.T) {
	f := newFixture(t)
	first := f.prepared(t)
	report, err := f.commitReport(t, "first report")
	require.NoError(t, err)

	req := f.researchRequest(t)
	req.Base = first
	again, err := f.git.PrepareResearch(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, first, again, "the base stays the empty commit")
	require.Equal(t, report.Commit(), f.reportTip(t), "and the branch keeps the report of the first attempt")
}

func TestPrepareResearch_ATaskThatNeverStartedGetsAFreshBranchWhateverWasLeftBehind(t *testing.T) {
	f := newFixture(t)
	f.prepared(t)
	_, err := f.commitReport(t, "left behind")
	require.NoError(t, err)

	again := f.prepared(t)

	require.Equal(t, again, f.reportTip(t), "no leftover report")
	require.Equal(t, again.String(), gitIn(t, f.source, "rev-list", "refs/heads/"+f.branch(t).String()))
}

func TestPrepareResearch_RefusesABaseThatIsNotTheFirstCommitOfTheBranch(t *testing.T) {
	f := newFixture(t)
	f.prepared(t)
	req := f.researchRequest(t)
	req.Base = mustHash(t, strings.Repeat("ab", 20))

	_, err := f.git.PrepareResearch(t.Context(), req)

	require.ErrorContains(t, err, "is not the first commit of its report branch")
}

func TestPrepareResearch_ATaskThatStartedButLostItsBranchIsRefusedAndNeverGivenAnotherBase(t *testing.T) {
	f := newFixture(t)
	base := f.prepared(t)
	require.NoError(t, f.git.DeleteBranch(t.Context(), f.repository(t), f.branch(t)))
	req := f.researchRequest(t)
	req.Base = base

	_, err := f.git.PrepareResearch(t.Context(), req)

	require.ErrorContains(t, err, "its report branch")
	require.ErrorContains(t, err, "is gone")
	branches, err := f.git.Branches(t.Context(), f.repository(t))
	require.NoError(t, err)
	require.Empty(t, branches, "nothing was created in its place")
}

func TestCommitFile_CommitsTheFileAsThePersonaWithTheEngineAsCommitterAndNothingElse(t *testing.T) {
	f := newFixture(t)
	base := f.prepared(t)

	subject, err := f.commitReport(t, "no final line break")

	require.NoError(t, err)
	require.Equal(t, gitIn(t, f.source, "rev-parse", f.branch(t).String()), subject.Commit().String())
	require.Equal(t, gitIn(t, f.source, "rev-parse", subject.Commit().String()+"^{tree}"), subject.Tree().String())
	require.Equal(t, base.String(), gitIn(t, f.source, "rev-parse", subject.Commit().String()+"^"))
	require.Equal(t, "Laurie Bream <laurie@scv.local>", gitIn(t, f.source, "log", "-1", "--format=%an <%ae>", subject.Commit().String()))
	require.Equal(t, "Silly-Cone Valley <engine@scv.local>", gitIn(t, f.source, "log", "-1", "--format=%cn <%ce>", subject.Commit().String()))
	require.Equal(t, "report.md", gitIn(t, f.source, "ls-tree", "-r", "--name-only", subject.Commit().String()))
	show, truncated, err := f.git.Show(t.Context(), f.source, subject.Commit(), domain.ResearchReportFile)
	require.NoError(t, err)
	require.False(t, truncated)
	require.Equal(t, "no final line break", show, "byte for byte")
	require.Empty(t, gitIn(t, f.source, "status", "--porcelain"), "the owner's working tree was not touched")
	require.NoFileExists(t, filepath.Join(f.source, domain.ResearchReportFile))
}

func TestCommitFile_RefusesWhenTheTipMovedAndLeavesTheBranchWhereItWas(t *testing.T) {
	f := newFixture(t)
	f.prepared(t)
	stale := f.fileCommit(t)
	moved, err := f.commitReport(t, "someone got there first")
	require.NoError(t, err)

	_, err = f.git.CommitFile(t.Context(), stale)

	require.ErrorContains(t, err, "update-ref")
	require.Equal(t, moved.Commit().String(), gitIn(t, f.source, "rev-parse", f.branch(t).String()))
}

func TestCommitFile_RunsNoHookPlantedInTheRepository(t *testing.T) {
	f := newFixture(t)
	f.prepared(t)
	planted := filepath.Join(t.TempDir(), "hook-ran")
	for _, name := range []string{"pre-commit", "commit-msg", "post-commit", "reference-transaction", "prepare-commit-msg", "post-index-change"} {
		hook := filepath.Join(f.source, ".git", "hooks", name)
		require.NoError(t, os.MkdirAll(filepath.Dir(hook), 0o755))
		require.NoError(t, os.WriteFile(hook, []byte("#!/bin/sh\ntouch "+planted+"\n"), 0o755))
	}

	_, err := f.commitReport(t, "report")

	require.NoError(t, err)
	require.NoFileExists(t, planted)
}

func TestCommitFile_RefusesAPathThatIsNotOneNameAndAMessageOrIdentityWithLineBreaks(t *testing.T) {
	f := newFixture(t)
	f.prepared(t)
	existing, err := f.commitReport(t, "an earlier report")
	require.NoError(t, err)
	base := f.fileCommit(t)
	blob := gitIn(t, f.source, "rev-parse", existing.Commit().String()+":"+domain.ResearchReportFile)
	injected := "report.md\n120000 blob " + blob + "\tevil"

	for name, change := range map[string]func(*gitrepo.FileCommit){
		"a folder":           func(c *gitrepo.FileCommit) { c.Path = "docs/report.md" },
		"a climb":            func(c *gitrepo.FileCommit) { c.Path = "../report.md" },
		"a second tree line": func(c *gitrepo.FileCommit) { c.Path = injected },
		"a tab":              func(c *gitrepo.FileCommit) { c.Path = "a\tb" },
		"an empty path":      func(c *gitrepo.FileCommit) { c.Path = "" },
		"a hidden path":      func(c *gitrepo.FileCommit) { c.Path = ".git" },
		"an empty message":   func(c *gitrepo.FileCommit) { c.Message = "" },
		"a trailer":          func(c *gitrepo.FileCommit) { c.Message = "a\n\nCo-authored-by: x" },
		"a name with a lt":   func(c *gitrepo.FileCommit) { c.AuthorName = "Laurie <x>" },
		"an email with nl":   func(c *gitrepo.FileCommit) { c.AuthorEmail = "a@b\nc" },
		"no name":            func(c *gitrepo.FileCommit) { c.AuthorName = "" },
	} {
		commit := base
		change(&commit)

		_, err := f.git.CommitFile(t.Context(), commit)

		require.Error(t, err, name)
		require.Equal(t, base.Parent.String(), gitIn(t, f.source, "rev-parse", f.branch(t).String()), name)
	}
}
