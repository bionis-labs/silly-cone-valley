package githost_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const readingJSON = `{"title":"Fix login","body":"Closes the bug.","state":"OPEN","isDraft":true,"baseRefName":"main","headRefName":"fix/login","reviewDecision":"CHANGES_REQUESTED","author":{"login":"zed"},` +
	`"statusCheckRollup":[{"__typename":"CheckRun","name":"lint","status":"COMPLETED","conclusion":"SUCCESS"},{"__typename":"CheckRun","name":"test","status":"IN_PROGRESS","conclusion":""},{"__typename":"StatusContext","context":"ci/legacy","state":"FAILURE"}],` +
	`"latestReviews":[{"author":{"login":"amy"},"state":"CHANGES_REQUESTED","body":"Please add a test."},{"author":{"login":"bo"},"state":"APPROVED","body":""}]}`

const shellEmit = "emit() { while IFS= read -r line || [ -n \"$line\" ]; do printf '%s\\n' \"$line\"; done < \"$1\"; }\n"

func ghReading(t *testing.T, view, diff string) (reading func() (domain.PullReading, error), calls func() string) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "view.json"), view, 0o644)
	write(t, filepath.Join(dir, "diff.txt"), diff, 0o644)
	host, _ := hostWithGH(t, shellEmit+"case \"$2\" in\nview) emit '"+filepath.Join(dir, "view.json")+"' ;;\ndiff) emit '"+filepath.Join(dir, "diff.txt")+"' ;;\nesac\necho \"$@\" >> '"+filepath.Join(dir, "calls")+"'\n")
	return func() (domain.PullReading, error) { return host.ReadPullRequest(t.Context(), pullRequest) },
		func() string {
			asked, err := os.ReadFile(filepath.Join(dir, "calls"))
			require.NoError(t, err)
			return string(asked)
		}
}

func TestReadPullRequest_ReadsTheFieldsTheChecksTheReviewsAndTheDiff(t *testing.T) {
	read, calls := ghReading(t, readingJSON, "diff --git a/x b/x\n+new\n")

	reading, err := read()

	require.NoError(t, err)
	require.Equal(t, domain.PullReading{
		Address: pullRequest, Title: "Fix login", Body: "Closes the bug.", Author: "zed", State: domain.PullOpen, Draft: true, Base: "main", Head: "fix/login",
		Checks:   []domain.PullCheck{{Name: "lint", Result: "success"}, {Name: "test", Result: "in_progress"}, {Name: "ci/legacy", Result: "failure"}},
		Decision: domain.DecisionChangesRequested,
		Opinions: []domain.PullOpinion{{Author: "amy", State: "CHANGES_REQUESTED", Body: "Please add a test."}, {Author: "bo", State: "APPROVED"}},
		Diff:     "diff --git a/x b/x\n+new",
	}, reading)
	require.Equal(t, "pr view "+pullRequest+" --json title,body,author,state,isDraft,baseRefName,headRefName,reviewDecision,statusCheckRollup,latestReviews\npr diff "+pullRequest+"\n", calls())
}

func TestReadPullRequest_ADiffOverTheCapIsCutOnALineAndSaysSo(t *testing.T) {
	line := strings.Repeat("x", 99) + "\n"
	read, _ := ghReading(t, readingJSON, strings.Repeat(line, 2000))

	reading, err := read()

	require.NoError(t, err)
	require.True(t, strings.HasSuffix(reading.Diff, "\n[diff cut at 120 KB]"))
	body := strings.TrimSuffix(reading.Diff, "\n[diff cut at 120 KB]")
	require.LessOrEqual(t, len(body), 120<<10)
	require.Greater(t, len(body), 120<<10-len(line))
	for _, kept := range strings.Split(body, "\n") {
		require.Len(t, kept, 99)
	}
}

func TestReadPullRequest_ADiffUnderTheCapIsKeptWhole(t *testing.T) {
	read, _ := ghReading(t, readingJSON, strings.Repeat("é", 60<<10-1))

	reading, err := read()

	require.NoError(t, err)
	require.NotContains(t, reading.Diff, "cut")
}

func TestReadPullRequest_AnAnswerThatIsNotAPullRequestIsAnError(t *testing.T) {
	for name, view := range map[string]string{
		"not json":      "Welcome to GitHub CLI",
		"unknown state": strings.Replace(readingJSON, `"OPEN"`, `"LIMBO"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			read, _ := ghReading(t, view, "")

			_, err := read()

			require.Error(t, err)
		})
	}
}

func TestReadPullRequest_AnAddressThatIsNotAPullRequestNeverReachesGh(t *testing.T) {
	host, log := hostWithGH(t, "echo '{}'\n")

	for _, bad := range []string{"-h", "--web", "https://github.com/o/r/issues/7", "7"} {
		_, err := host.ReadPullRequest(t.Context(), bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
	require.NoFileExists(t, log)
}

func ghReviewing(t *testing.T) (review func(address string, verdict domain.PullReviewVerdict, body string) error, argv, stdin func() string) {
	t.Helper()
	dir := t.TempDir()
	host, log := hostWithGH(t, "while IFS= read -r line || [ -n \"$line\" ]; do printf '%s\\n' \"$line\"; done > '"+filepath.Join(dir, "stdin")+"'\n")
	read := func(path string) func() string {
		return func() string {
			text, err := os.ReadFile(path)
			require.NoError(t, err)
			return string(text)
		}
	}
	return func(address string, verdict domain.PullReviewVerdict, body string) error {
		return host.ReviewPullRequest(t.Context(), address, verdict, body)
	}, read(log), read(filepath.Join(dir, "stdin"))
}

func TestReviewPullRequest_EachVerdictBecomesItsFlagAndTheBodyTravelsOnStandardInput(t *testing.T) {
	for verdict, flag := range map[domain.PullReviewVerdict]string{
		domain.PullReviewComment: "--comment", domain.PullReviewApprove: "--approve", domain.PullReviewRequestChanges: "--request-changes",
	} {
		t.Run(string(verdict), func(t *testing.T) {
			review, argv, stdin := ghReviewing(t)

			require.NoError(t, review(pullRequest, verdict, "- looks `odd`; $(rm -rf /)\n"))

			require.Equal(t, "pr review "+pullRequest+" "+flag+" --body-file -\n", argv())
			require.Equal(t, "- looks `odd`; $(rm -rf /)\n", stdin())
		})
	}
}

func TestReviewPullRequest_AnApprovalMayHaveNoBodyAndSendsNone(t *testing.T) {
	review, argv, _ := ghReviewing(t)

	require.NoError(t, review(pullRequest, domain.PullReviewApprove, ""))

	require.Equal(t, "pr review "+pullRequest+" --approve\n", argv())
}

func TestReviewPullRequest_AnythingThatIsNotAWellFormedReviewNeverReachesGh(t *testing.T) {
	host, log := hostWithGH(t, "exit 0\n")

	for name, c := range map[string]struct {
		address string
		verdict domain.PullReviewVerdict
		body    string
	}{
		"flag as address":        {"--approve", domain.PullReviewComment, "x"},
		"issue address":          {"https://github.com/o/r/issues/7", domain.PullReviewComment, "x"},
		"unknown verdict":        {pullRequest, "dismiss", "x"},
		"empty comment":          {pullRequest, domain.PullReviewComment, "  "},
		"empty request":          {pullRequest, domain.PullReviewRequestChanges, ""},
		"body over the cap":      {pullRequest, domain.PullReviewComment, strings.Repeat("a", domain.MaxPullReviewRunes+1)},
		"verdict that is a flag": {pullRequest, "--approve", "x"},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, host.ReviewPullRequest(t.Context(), c.address, c.verdict, c.body), domain.ErrInvalid)
			require.NoFileExists(t, log)
		})
	}
}

func TestReviewPullRequest_WhatGhRefusesComesBackAsTheError(t *testing.T) {
	host, _ := hostWithGH(t, "echo 'GraphQL: Can not approve your own pull request' >&2\nexit 1\n")

	err := host.ReviewPullRequest(t.Context(), pullRequest, domain.PullReviewApprove, "")

	require.ErrorContains(t, err, "Can not approve your own pull request")
}
