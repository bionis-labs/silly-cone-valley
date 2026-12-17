package githost_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPullRequestPhase_NamesDraftOpenMergedAndClosed(t *testing.T) {
	cases := []struct{ state, draft, want string }{
		{"OPEN", "true", "draft"}, {"OPEN", "false", "open"}, {"MERGED", "false", "merged"}, {"CLOSED", "false", "closed"},
	}
	for _, c := range cases {
		t.Run(c.want, func(t *testing.T) {
			host, log := hostWithGH(t, `printf '{"state":"`+c.state+`","isDraft":`+c.draft+`}\n'`)

			phase, err := host.PullRequestPhase(t.Context(), pullRequest)

			require.NoError(t, err)
			require.Equal(t, c.want, phase)
			asked, err := os.ReadFile(log)
			require.NoError(t, err)
			require.Equal(t, "pr view "+pullRequest+" --json state,isDraft\n", string(asked))
		})
	}
}

func TestPullRequestPhase_AnAnswerThatIsNotAStateIsAnError(t *testing.T) {
	host, _ := hostWithGH(t, "echo 'Welcome to GitHub CLI'\n")

	_, err := host.PullRequestPhase(t.Context(), pullRequest)

	require.Error(t, err)
}

func TestMarkPullRequestReady_AsksGhToTakeTheDraftOffTheRecordedAddress(t *testing.T) {
	host, log := hostWithGH(t, "exit 0\n")

	require.NoError(t, host.MarkPullRequestReady(t.Context(), pullRequest))

	asked, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, "pr ready "+pullRequest+"\n", string(asked))
}

func TestMergePullRequest_TriesTheNextMethodOnlyWhenTheRepositoryDoesNotAllowTheLast(t *testing.T) {
	host, log := hostWithGH(t, "case \"$*\" in *--squash*) echo 'Squash merges are not allowed on this repository.' >&2; exit 1;; esac\nexit 0\n")

	require.NoError(t, host.MergePullRequest(t.Context(), pullRequest))

	asked, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, "pr merge "+pullRequest+" --merge\n", string(asked))
}

func TestMergePullRequest_AnyOtherFailureStopsAtOnceAndCarriesGhsWords(t *testing.T) {
	host, log := hostWithGH(t, "echo 'Pull request is still a draft' >&2\nexit 1\n")

	err := host.MergePullRequest(t.Context(), pullRequest)

	require.ErrorContains(t, err, "Pull request is still a draft")
	asked, readErr := os.ReadFile(log)
	require.NoError(t, readErr)
	require.Equal(t, "pr merge "+pullRequest+" --squash\n", string(asked))
}

func TestPullRequestActions_WithoutGhNothingIsDone(t *testing.T) {
	host, _ := hostWithGH(t, "")

	require.ErrorContains(t, host.MarkPullRequestReady(t.Context(), pullRequest), "gh is not installed")
	require.ErrorContains(t, host.MergePullRequest(t.Context(), pullRequest), "gh is not installed")
}
