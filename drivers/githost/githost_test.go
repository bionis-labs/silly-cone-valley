package githost_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
	"github.com/bionis-labs/silly-cone-valley/internal/gittest"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const taskUID = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

var _ task.Lander = (*githost.Host)(nil)

type world struct {
	t       *testing.T
	host    *githost.Host
	origin  string
	owner   string
	clone   string
	bin     string
	ghLog   string
	scratch string
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := gittest.Command(t.Context(), args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
}

func newWorld(t *testing.T) *world {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	w := &world{t: t, origin: filepath.Join(root, "origin.git"), owner: filepath.Join(root, "owner"), clone: filepath.Join(root, "clone"), bin: filepath.Join(root, "bin"), ghLog: filepath.Join(root, "gh.log")}
	gitIn(t, root, "init", "--quiet", "--bare", "--initial-branch=main", w.origin)
	gitIn(t, root, "clone", "--quiet", w.origin, w.owner)
	gitIn(t, w.owner, "config", "user.name", "Owner")
	gitIn(t, w.owner, "config", "user.email", "owner@example.com")
	write(t, filepath.Join(w.owner, "README.md"), "hello\n", 0o644)
	gitIn(t, w.owner, "add", ".")
	gitIn(t, w.owner, "commit", "--quiet", "-m", "base")
	gitIn(t, w.owner, "push", "--quiet", "origin", "main")
	gitIn(t, w.owner, "worktree", "add", "--quiet", "-b", "scv/"+taskUID, w.clone)
	require.NoError(t, os.MkdirAll(w.bin, 0o755))
	w.scratch = filepath.Join(root, "scratch")
	w.useHost(t, w.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	w.fakeGH("https://github.com/o/r/pull/7", false, false)
	return w
}

func (w *world) useHost(t *testing.T, path string) {
	t.Helper()
	host, err := githost.New(w.scratch, append(os.Environ(), "PATH="+path))
	require.NoError(t, err)
	w.host = host
}

func (w *world) fakeGH(url string, existing, failCreate bool) {
	script := `#!/bin/sh
echo "$@" >> '` + w.ghLog + `'
case "$2" in
list) ` + map[bool]string{true: `echo ` + url + `; exit 0`, false: `exit 0`}[existing] + ` ;;
create) cat > '` + w.ghLog + `.body'; ` + map[bool]string{true: `echo "boom: not logged in" >&2; exit 1`, false: `echo; echo ` + url}[failCreate] + ` ;;
view) echo '{"state":"OPEN","isDraft":true}' ;;
esac
`
	write(w.t, filepath.Join(w.bin, "gh"), script, 0o755)
}

func (w *world) commit(name string) string {
	write(w.t, filepath.Join(w.clone, name), name+"\n", 0o644)
	gitIn(w.t, w.clone, "add", ".")
	gitIn(w.t, w.clone, "commit", "--quiet", "-m", name)
	return gitIn(w.t, w.clone, "rev-parse", "HEAD")
}

func (w *world) request(commit string) task.LandRequest {
	repository, err := domain.ParseRepository(w.owner)
	require.NoError(w.t, err)
	base, _ := domain.ParseBranch("main")
	id, err := domain.ParseTaskID(taskUID)
	require.NoError(w.t, err)
	hash, err := domain.ParseGitHash(commit)
	require.NoError(w.t, err)
	return task.LandRequest{Repository: repository, Task: id, Stage: domain.StageDraftPR, Commit: hash, Base: base, Title: "Add rate limiting", Body: "Receipts: build pass"}
}

func (w *world) originBranch() string {
	return gitIn(w.t, w.origin, "rev-parse", "refs/heads/scv/"+taskUID)
}

func TestLand_PushesTheVerifiedCommitAndOpensADraftPullRequest(t *testing.T) {
	w := newWorld(t)
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.Equal(t, commit, w.originBranch())
	require.Equal(t, "https://github.com/o/r/pull/7", got.Landing.PullRequest())
	require.Equal(t, "scv/"+taskUID, got.Landing.Branch().String())
	require.Empty(t, got.Note)
	log, _ := os.ReadFile(w.ghLog)
	require.Contains(t, string(log), "pr list --head scv/"+taskUID+" --state open")
	require.Contains(t, string(log), "pr create --draft --head scv/"+taskUID+" --base main --title Add rate limiting --body-file -")
	body, _ := os.ReadFile(w.ghLog + ".body")
	require.Equal(t, "Receipts: build pass", string(body))
}

func TestLand_ACommitThatIsNotInTheRepositoryIsRefusedAndNothingIsPushed(t *testing.T) {
	w := newWorld(t)
	w.commit("one.txt")
	gone := strings.Repeat("ab", 20)

	_, err := w.host.Land(t.Context(), w.request(gone))

	require.ErrorContains(t, err, "is not in the repository")
	_, lookupErr := exec.CommandContext(t.Context(), "git", "-C", w.origin, "rev-parse", "--verify", "refs/heads/scv/"+taskUID).CombinedOutput()
	require.Error(t, lookupErr)
}

func TestLand_NeverRunsTheOwnersHooks(t *testing.T) {
	w := newWorld(t)
	marker := filepath.Join(t.TempDir(), "ran")
	hook := "#!/bin/sh\ntouch " + marker + "\n"
	write(t, filepath.Join(w.owner, ".git", "hooks", "pre-push"), hook, 0o755)
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.NoFileExists(t, marker)
}

func TestLand_AtThePushedStageOnlyThePushHappensAndGhIsNeverAsked(t *testing.T) {
	w := newWorld(t)
	commit := w.commit("work.txt")
	req := w.request(commit)
	req.Stage = domain.StagePushed

	got, err := w.host.Land(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, commit, w.originBranch())
	require.True(t, got.Landing.Pushed())
	require.Empty(t, got.Landing.PullRequest())
	require.NoFileExists(t, w.ghLog)
}

func TestLand_AtTheOpenStageThePullRequestIsCreatedWithoutTheDraftFlag(t *testing.T) {
	w := newWorld(t)
	commit := w.commit("work.txt")
	req := w.request(commit)
	req.Stage = domain.StageOpenPR

	got, err := w.host.Land(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, "https://github.com/o/r/pull/7", got.Landing.PullRequest())
	log, _ := os.ReadFile(w.ghLog)
	require.Contains(t, string(log), "pr create --head scv/"+taskUID)
	require.NotContains(t, string(log), "--draft")
}

func TestLand_AtTheOpenStageAnExistingDraftIsMarkedReadyAndNotCreatedAgain(t *testing.T) {
	w := newWorld(t)
	w.fakeGH("https://github.com/o/r/pull/3", true, false)
	commit := w.commit("work.txt")
	req := w.request(commit)
	req.Stage = domain.StageOpenPR

	got, err := w.host.Land(t.Context(), req)

	require.NoError(t, err)
	require.Equal(t, "https://github.com/o/r/pull/3", got.Landing.PullRequest())
	log, _ := os.ReadFile(w.ghLog)
	require.Contains(t, string(log), "pr ready https://github.com/o/r/pull/3")
	require.NotContains(t, string(log), "pr create")
}

func TestLand_WithNoRecordedCommitNothingIsPushed(t *testing.T) {
	w := newWorld(t)
	w.commit("one.txt")
	req := w.request(strings.Repeat("ab", 20))
	req.Commit = domain.GitHash{}

	_, err := w.host.Land(t.Context(), req)

	require.ErrorContains(t, err, "no recorded commit")
	_, lookupErr := exec.CommandContext(t.Context(), "git", "-C", w.origin, "rev-parse", "--verify", "refs/heads/scv/"+taskUID).CombinedOutput()
	require.Error(t, lookupErr)
}

func TestLand_AnExistingPullRequestIsReusedAndNotCreatedAgain(t *testing.T) {
	w := newWorld(t)
	w.fakeGH("https://github.com/o/r/pull/3", true, false)
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.Equal(t, "https://github.com/o/r/pull/3", got.Landing.PullRequest())
	log, _ := os.ReadFile(w.ghLog)
	require.NotContains(t, string(log), "pr create")
}

func TestLand_LandingTwiceIsHarmless(t *testing.T) {
	w := newWorld(t)
	commit := w.commit("work.txt")
	first, err := w.host.Land(t.Context(), w.request(commit))
	require.NoError(t, err)
	w.fakeGH("https://github.com/o/r/pull/7", true, false)

	second, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.Equal(t, first.Landing, second.Landing)
}

func TestLand_WithoutGhTheBranchIsPushedAndTheNoteSaysWhy(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, os.Remove(filepath.Join(w.bin, "gh")))
	w.useHost(t, w.bin+string(os.PathListSeparator)+filepath.Dir(mustLook(t, "git"))+string(os.PathListSeparator)+"/usr/bin:/bin")
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.Equal(t, commit, w.originBranch())
	require.Empty(t, got.Landing.PullRequest())
	require.Equal(t, "The branch is pushed. gh is not installed, so no pull request was opened.", got.Note)
}

func mustLook(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	require.NoError(t, err)
	return p
}

func TestLand_AFailingGhFallsBackToTheCompareAddressWithItsMessage(t *testing.T) {
	w := newWorld(t)
	w.fakeGH("https://github.com/o/r/pull/7", false, true)
	gitIn(t, w.owner, "config", "url."+w.origin+".insteadOf", "git@github.com:o/r.git")
	gitIn(t, w.owner, "remote", "set-url", "origin", "git@github.com:o/r.git")
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.Empty(t, got.Landing.PullRequest())
	require.Equal(t, "https://github.com/o/r/compare/main...scv/"+taskUID, got.Landing.Compare())
	headline, detail, hasDetail := strings.Cut(got.Note, "\n\n")
	require.Equal(t, "The branch is pushed. The draft pull request could not be opened.", headline)
	require.True(t, hasDetail)
	require.Contains(t, detail, "not logged in")
}

func TestLand_TheDetailOfAFailingGhNeverCarriesATokenOrTheCredentialsOfAnAddress(t *testing.T) {
	w := newWorld(t)
	w.fakeGH("https://github.com/o/r/pull/7", false, true)
	write(t, filepath.Join(w.bin, "gh"), "#!/bin/sh\ncase \"$2\" in\nlist) exit 0 ;;\ncreate) cat >/dev/null; echo \"fatal: https://me:hunter2@github.com/o/r token ghp_abcdefghijklmnopqrstuvwxyz0123456789 and github_pat_11ABCDEFG0123456789_abcdefghijklmnopqrstuvwxyz\" >&2; exit 1 ;;\nesac\n", 0o755)
	gitIn(t, w.owner, "config", "url."+w.origin+".insteadOf", "git@github.com:o/r.git")
	gitIn(t, w.owner, "remote", "set-url", "origin", "git@github.com:o/r.git")
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	for _, secret := range []string{"hunter2", "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "github_pat_11ABCDEFG0123456789"} {
		require.NotContains(t, got.Note, secret)
	}
	require.Contains(t, got.Note, "fatal: https://github.com/o/r token [removed] and [removed]")
}

func TestLand_WithoutAnOriginThereIsNothingToPushTo(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.owner, "remote", "remove", "origin")
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.request(commit))

	require.ErrorIs(t, err, task.ErrNoRemote)
}

func TestCompareURL_UnderstandsTheGitHubFormsAndNothingElse(t *testing.T) {
	base, _ := domain.ParseBranch("main")
	branch, _ := domain.ParseBranch("scv/x")
	want := "https://github.com/o/r/compare/main...scv/x"
	for _, remote := range []string{
		"https://github.com/o/r.git", "https://github.com/o/r", "https://user@github.com/o/r.git", "git@github.com:o/r.git", "ssh://git@github.com/o/r.git", "https://github.com/o/r/",
	} {
		require.Equal(t, want, githost.CompareURL(remote, base, branch), remote)
	}
	for _, remote := range []string{"/local/path", "https://gitlab.com/o/r.git", "https://evil.example/github.com/o/r", "file:///x", ""} {
		require.Empty(t, githost.CompareURL(remote, base, branch), remote)
	}
	odd, _ := domain.ParseBranch("a#b")
	require.Equal(t, "https://github.com/o/r/compare/a%23b...scv/x", githost.CompareURL("git@github.com:o/r.git", odd, branch))
}

func TestLand_NoOtherHookOfTheOwnersRepositoryRuns(t *testing.T) {
	w := newWorld(t)
	marker := filepath.Join(t.TempDir(), "ran")
	commit := w.commit("work.txt")
	write(t, filepath.Join(w.owner, ".git", "hooks", "reference-transaction"), "#!/bin/sh\ntouch "+marker+"\n", 0o755)

	_, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	require.NoFileExists(t, marker)
}

func TestLand_APullRequestIsLookedForAndOpenedInTheOriginRepositoryNotWhateverGhGuesses(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.owner, "config", "url."+w.origin+".insteadOf", "git@github.com:o/r.git")
	gitIn(t, w.owner, "remote", "set-url", "origin", "git@github.com:o/r.git")
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.request(commit))

	require.NoError(t, err)
	log, _ := os.ReadFile(w.ghLog)
	require.Equal(t, 2, strings.Count(string(log), "--repo o/r"), "the list and the create both name the repository")
}

const goalBranch = "scv/goal-9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func (w *world) goalRequest(t *testing.T, commit string) task.LandRequest {
	t.Helper()
	req := w.request(commit)
	branch, err := domain.ParseBranch(goalBranch)
	require.NoError(t, err)
	req.Task, req.Branch = "", branch
	return req
}

func TestLand_ARecordedCommitIsPushedWhateverTheTaskBranchHasMovedTo(t *testing.T) {
	w := newWorld(t)
	chosen := w.commit("one.txt")
	w.commit("two.txt")

	_, err := w.host.Land(t.Context(), w.request(chosen))

	require.NoError(t, err)
	require.Equal(t, chosen, w.originBranch())
}

func TestLand_AGoalBranchIsPushedFromTheOwnersRepository(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	commit := w.commit("work.txt")

	got, err := w.host.Land(t.Context(), w.goalRequest(t, commit))

	require.NoError(t, err)
	require.Equal(t, commit, gitIn(t, w.origin, "rev-parse", "refs/heads/"+goalBranch))
	require.Equal(t, goalBranch, got.Landing.Branch().String())
	require.Equal(t, "https://github.com/o/r/pull/7", got.Landing.PullRequest())
	log, _ := os.ReadFile(w.ghLog)
	require.Contains(t, string(log), "pr create --draft --head "+goalBranch+" --base main")
}

func TestLand_AGoalBranchWithoutAnOriginInTheOwnersRepositoryIsRefused(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	commit := w.commit("work.txt")
	gitIn(t, w.owner, "remote", "remove", "origin")

	_, err := w.host.Land(t.Context(), w.goalRequest(t, commit))

	require.ErrorIs(t, err, task.ErrNoRemote)
}

func TestLand_AGoalBranchIsPushedToThePushAddressOfTheOwnersOriginNotItsFetchAddress(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.origin)
	pushTarget := filepath.Join(root, "push-target.git")
	gitIn(t, root, "init", "--quiet", "--bare", "--initial-branch=main", pushTarget)
	gitIn(t, w.owner, "config", "remote.origin.pushurl", pushTarget)
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.goalRequest(t, commit))

	require.NoError(t, err)
	require.Equal(t, commit, gitIn(t, pushTarget, "rev-parse", "refs/heads/"+goalBranch))
	_, lookup := exec.CommandContext(t.Context(), "git", "-C", w.origin, "rev-parse", "--verify", "refs/heads/"+goalBranch).CombinedOutput()
	require.Error(t, lookup, "the fetch address got nothing")
}

func TestLand_AFailedPushNeverPutsTheCredentialsOfThePushAddressInTheError(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.owner, "config", "remote.origin.pushurl", "https://x-access-token:ghp_SECRETSECRET@127.0.0.1:9/o/r.git")
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.goalRequest(t, commit))

	require.Error(t, err)
	require.NotContains(t, err.Error(), "ghp_SECRETSECRET")
	require.NotContains(t, err.Error(), "x-access-token")
	require.Contains(t, err.Error(), "127.0.0.1:9/o/r.git", "the address without its credentials still says where the push went")
}

func TestLand_ABareOwnerRepositoryLendsItsOriginToBothKindsOfLanding(t *testing.T) {
	w := newWorld(t)
	taskCommit := w.commit("task.txt")
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	goalCommit := w.commit("goal.txt")
	bare := filepath.Join(filepath.Dir(w.origin), "owner-bare.git")
	gitIn(t, filepath.Dir(bare), "clone", "--quiet", "--bare", w.owner, bare)
	gitIn(t, bare, "remote", "set-url", "origin", w.origin)
	repository, err := domain.ParseRepository(bare)
	require.NoError(t, err)
	taskReq := w.request(taskCommit)
	taskReq.Repository = repository
	goalReq := w.goalRequest(t, goalCommit)
	goalReq.Repository = repository

	_, taskErr := w.host.Land(t.Context(), taskReq)
	_, goalErr := w.host.Land(t.Context(), goalReq)

	require.NoError(t, taskErr)
	require.Equal(t, taskCommit, w.originBranch())
	require.NoError(t, goalErr)
	require.Equal(t, goalCommit, gitIn(t, w.origin, "rev-parse", "refs/heads/"+goalBranch))
}

func TestLand_AGoalBranchHonoursAPushInsteadOfRewriteOfTheOwnersConfiguration(t *testing.T) {
	w := newWorld(t)
	root := filepath.Dir(w.origin)
	pushTarget := filepath.Join(root, "rewritten.git")
	gitIn(t, root, "init", "--quiet", "--bare", "--initial-branch=main", pushTarget)
	gitIn(t, w.owner, "config", "url."+pushTarget+".pushInsteadOf", w.origin)
	gitIn(t, w.clone, "checkout", "--quiet", "-B", goalBranch)
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.goalRequest(t, commit))

	require.NoError(t, err)
	require.Equal(t, commit, gitIn(t, pushTarget, "rev-parse", "refs/heads/"+goalBranch))
}

func TestRedacted_RemovesEveryFormOfCredentialAndKeepsTheRestOfTheText(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"a classic token":                      {"token ghp_abcdefghijklmnopqrstuvwxyz0123456789 end", "token [removed] end"},
		"an oauth token":                       {"gho_abcdefghijklmnopqrstuvwxyz0123456789", "[removed]"},
		"a server token":                       {"ghs_abcdefghijklmnopqrstuvwxyz0123456789", "[removed]"},
		"a user token":                         {"ghu_abcdefghijklmnopqrstuvwxyz0123456789", "[removed]"},
		"a refresh token":                      {"ghr_abcdefghijklmnopqrstuvwxyz0123456789", "[removed]"},
		"a fine grained token":                 {"github_pat_11ABCDEFG0123456789_abcdefghijklmnopqrstuvwxyz", "[removed]"},
		"a token glued to a word":              {"failedghp_abcdefghijklmnopqrstuvwxyz0123456789tail", "failed[removed]"},
		"a bearer header":                      {"> Authorization: Bearer abc.def-123", "> [removed]"},
		"a token header in any case":           {"authorization: token abcdef", "[removed]"},
		"a basic header":                       {"Authorization: Basic dXNlcjpwYXNz", "[removed]"},
		"a bare authorization value":           {"Authorization: abcdef", "[removed]"},
		"an access token header":               {"x-access-token: abcdef", "[removed]"},
		"an access token user in an address":   {"https://x-access-token:abcdef@github.com/o/r", "https://github.com/o/r"},
		"a forty character hex token":          {"token 0123456789abcdef0123456789abcdef01234567 here", "token [removed] here"},
		"a password with an unencoded at sign": {"fatal: https://me:p@ss@github.com/o/r failed", "fatal: https://github.com/o/r failed"},
		"a password with a slash":              {"https://me:pa/ss@github.com/o/r", "https://github.com/o/r"},
		"a dotted user and a slash":            {"https://first.last:pa/ss@h.com", "https://h.com"},
		"a token with a slash":                 {"https://to/ken@h.com", "https://h.com"},
		"an empty user and a slash":            {"https://:to/ken@h.com", "https://h.com"},
		"an address for a user":                {"https://me@corp.com:pa/ss@h.com", "https://h.com"},
		"at signs and slashes":                 {"https://u:p@s/s@h.com", "https://h.com"},
		"a slash before an at sign":            {"https://u:p/s@s@h.com", "https://h.com"},
		"an address without credentials":       {"https://github.com/o/r/compare/main...scv/x", "https://github.com/o/r/compare/main...scv/x"},
		"plain words":                          {"exit status 1: not logged in", "exit status 1: not logged in"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.want, githost.Redacted(c.in))
		})
	}
}

func TestLand_AFailedPushNeverCarriesATokenInTheErrorItReturns(t *testing.T) {
	w := newWorld(t)
	gitIn(t, w.owner, "config", "remote.origin.pushurl", "https://me:ghp_abcdefghijklmnopqrstuvwxyz0123456789@127.0.0.1:1/o/r.git")
	commit := w.commit("work.txt")

	_, err := w.host.Land(t.Context(), w.request(commit))

	require.Error(t, err)
	require.NotContains(t, err.Error(), "ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	require.NotContains(t, err.Error(), "me:ghp_")
}
