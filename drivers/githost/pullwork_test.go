package githost_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func viewJSON(state, author string, cross bool) string {
	cross_ := "false"
	if cross {
		cross_ = "true"
	}
	return `{"state":"` + state + `","isDraft":false,"author":{"login":"` + author + `"},"headRefName":"feature/login","headRefOid":"` + headCommit + `","isCrossRepository":` + cross_ + `,"number":7,"url":"` + pullRequest + `"}`
}

func ghAnswering(view, viewer string) string {
	return "case \"$1\" in\npr) printf '%s\\n' '" + view + "' ;;\napi) echo " + viewer + " ;;\nesac\n"
}

func TestPullRequestHead_ReadsTheHeadTheAuthorAndWhetherItIsTheViewersOwnPullRequestInTheSameRepository(t *testing.T) {
	host, log := hostWithGH(t, ghAnswering(viewJSON("OPEN", "Zed", false), "zed"))

	head, err := host.PullRequestHead(t.Context(), pullRequest)

	require.NoError(t, err)
	require.Equal(t, domain.PullHead{
		Address: pullRequest, Repo: "o/r", Number: 7, Author: "Zed", HeadBranch: "feature/login", HeadCommit: mustHash(t, headCommit),
		Open: true, SameRepo: true, ByViewer: true,
	}, head)
	asked, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, "api user --jq .login\n", string(asked))
}

func TestPullRequestHead_AClosedForkedOrForeignPullRequestSaysSo(t *testing.T) {
	host, _ := hostWithGH(t, ghAnswering(viewJSON("MERGED", "someone-else", true), "zed"))

	head, err := host.PullRequestHead(t.Context(), pullRequest)

	require.NoError(t, err)
	require.False(t, head.Open)
	require.False(t, head.SameRepo)
	require.False(t, head.ByViewer)
}

func TestPullRequestHead_AnAddressThatIsNotAPullRequestNeverReachesGh(t *testing.T) {
	host, log := hostWithGH(t, ghAnswering(viewJSON("OPEN", "zed", false), "zed"))

	for _, bad := range []string{"-h", "https://github.com/o/r/issues/7", "o/r#7"} {
		_, err := host.PullRequestHead(t.Context(), bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	require.NoFileExists(t, log)
}

func TestPullRequestHead_AnAnswerThatDoesNotFitTheAddressIsAnError(t *testing.T) {
	for name, script := range map[string]string{
		"another number": ghAnswering(strings.Replace(viewJSON("OPEN", "zed", false), `"number":7`, `"number":8`, 1), "zed"),
		"no head commit": ghAnswering(strings.Replace(viewJSON("OPEN", "zed", false), headCommit, "", 1), "zed"),
		"not json":       "echo 'Welcome to GitHub CLI'\n",
		"no viewer":      "case \"$1\" in\npr) printf '%s\\n' '" + viewJSON("OPEN", "zed", false) + "' ;;\napi) echo 'not logged in' >&2; exit 1 ;;\nesac\n",
	} {
		t.Run(name, func(t *testing.T) {
			host, _ := hostWithGH(t, script)

			_, err := host.PullRequestHead(t.Context(), pullRequest)

			require.Error(t, err)
		})
	}
}

func TestPullRequestHead_WithoutGhNothingIsRead(t *testing.T) {
	host, _ := hostWithGH(t, "")

	_, err := host.PullRequestHead(t.Context(), pullRequest)

	require.ErrorContains(t, err, "gh is not installed")
}

func mustHash(t *testing.T, s string) domain.GitHash {
	t.Helper()
	hash, err := domain.ParseGitHash(s)
	require.NoError(t, err)
	return hash
}

func branchOf(t *testing.T, name string) domain.Branch {
	t.Helper()
	branch, err := domain.ParseBranch(name)
	require.NoError(t, err)
	return branch
}

func (w *world) pullRequestBranchOnOrigin(t *testing.T) string {
	t.Helper()
	other := filepath.Join(filepath.Dir(w.origin), "teammate")
	gitIn(t, filepath.Dir(w.origin), "clone", "--quiet", w.origin, other)
	gitIn(t, other, "config", "user.name", "Teammate")
	gitIn(t, other, "config", "user.email", "teammate@example.com")
	gitIn(t, other, "checkout", "--quiet", "-b", "feature/login")
	write(t, filepath.Join(other, "feature.txt"), "feature\n", 0o644)
	gitIn(t, other, "add", ".")
	gitIn(t, other, "commit", "--quiet", "-m", "feature")
	gitIn(t, other, "push", "--quiet", "origin", "feature/login")
	return gitIn(t, other, "rev-parse", "HEAD")
}

func TestFetchCommit_BringsTheHeadOfThePullRequestBranchIntoTheCloneAndAskingAgainChangesNothing(t *testing.T) {
	w := newWorld(t)
	head := w.pullRequestBranchOnOrigin(t)
	repository, err := domain.ParseRepository(w.owner)
	require.NoError(t, err)
	require.Error(t, exec.CommandContext(t.Context(), "git", "-C", w.owner, "cat-file", "-e", head+"^{commit}").Run())

	require.NoError(t, w.host.FetchCommit(t.Context(), repository, branchOf(t, "feature/login"), mustHash(t, head)))
	require.NoError(t, w.host.FetchCommit(t.Context(), repository, branchOf(t, "feature/login"), mustHash(t, head)))

	require.Equal(t, head, gitIn(t, w.owner, "rev-parse", head+"^{commit}"))
}

func TestFetchCommit_ABranchThatMovedOnSinceItWasReadIsAnErrorAndNeverAGuess(t *testing.T) {
	w := newWorld(t)
	w.pullRequestBranchOnOrigin(t)
	repository, err := domain.ParseRepository(w.owner)
	require.NoError(t, err)

	err = w.host.FetchCommit(t.Context(), repository, branchOf(t, "feature/login"), mustHash(t, strings.Repeat("ab", 20)))

	require.ErrorContains(t, err, "moved after it was read")
}

func TestFetchCommit_ABranchOriginDoesNotHaveIsAnError(t *testing.T) {
	w := newWorld(t)
	repository, err := domain.ParseRepository(w.owner)
	require.NoError(t, err)

	err = w.host.FetchCommit(t.Context(), repository, branchOf(t, "no-such-branch"), mustHash(t, strings.Repeat("ab", 20)))

	require.Error(t, err)
}

func TestLand_AGoalOnAPullRequestPushesToThePullRequestBranchAndOpensNoPullRequest(t *testing.T) {
	w := newWorld(t)
	head := w.pullRequestBranchOnOrigin(t)
	gitIn(t, w.owner, "fetch", "--quiet", "origin", "feature/login")
	write(t, w.owner+"/fix.txt", "fix\n", 0o644)
	gitIn(t, w.owner, "checkout", "--quiet", "--detach", head)
	gitIn(t, w.owner, "add", ".")
	gitIn(t, w.owner, "commit", "--quiet", "-m", "fix")
	fix := gitIn(t, w.owner, "rev-parse", "HEAD")
	req := w.request(fix)
	req.Branch, req.PullRequest = branchOf(t, "feature/login"), pullRequest

	got, err := w.host.Land(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, fix, gitIn(t, w.origin, "rev-parse", "refs/heads/feature/login"))
	require.Equal(t, pullRequest, got.Landing.PullRequest())
	require.Equal(t, "feature/login", got.Landing.Branch().String())
	require.Empty(t, got.Note)
	require.NoFileExists(t, w.ghLog)
}

func TestLand_AGoalOnAPullRequestWhoseBranchMovedOnIsRefusedAndNeverForced(t *testing.T) {
	w := newWorld(t)
	head := w.pullRequestBranchOnOrigin(t)
	gitIn(t, w.owner, "fetch", "--quiet", "origin", "feature/login")
	gitIn(t, w.owner, "checkout", "--quiet", "--detach", head)
	write(t, w.owner+"/mine.txt", "mine\n", 0o644)
	gitIn(t, w.owner, "add", ".")
	gitIn(t, w.owner, "commit", "--quiet", "-m", "mine")
	mine := gitIn(t, w.owner, "rev-parse", "HEAD")
	gitIn(t, w.owner, "checkout", "--quiet", "--detach", head)
	write(t, w.owner+"/theirs.txt", "theirs\n", 0o644)
	gitIn(t, w.owner, "add", ".")
	gitIn(t, w.owner, "commit", "--quiet", "-m", "theirs")
	theirs := gitIn(t, w.owner, "rev-parse", "HEAD")
	gitIn(t, w.owner, "push", "--quiet", "origin", theirs+":refs/heads/feature/login")
	req := w.request(mine)
	req.Branch, req.PullRequest = branchOf(t, "feature/login"), pullRequest

	_, err := w.host.Land(t.Context(), req)

	require.ErrorContains(t, err, "moved since the work started")
	require.Equal(t, theirs, gitIn(t, w.origin, "rev-parse", "refs/heads/feature/login"))
}
