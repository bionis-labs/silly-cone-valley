package githost_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
)

const (
	pullRequest = "https://github.com/o/r/pull/7"
	headCommit  = "c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3c3"
)

func hostWithGH(t *testing.T, script string) (*githost.Host, string) {
	t.Helper()
	root := t.TempDir()
	bin, log := filepath.Join(root, "bin"), filepath.Join(root, "gh.log")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	if script != "" {
		write(t, filepath.Join(bin, "gh"), "#!/bin/sh\necho \"$@\" > '"+log+"'\n"+script, 0o755)
	}
	host, err := githost.New(filepath.Join(root, "scratch"), append(os.Environ(), "PATH="+bin))
	require.NoError(t, err)
	return host, log
}

func TestPullRequest_ReadsTheStateAndHeadThatGhReportsForTheRecordedAddress(t *testing.T) {
	cases := []struct {
		state  string
		merged bool
	}{{"MERGED", true}, {"OPEN", false}, {"CLOSED", false}}
	for _, c := range cases {
		t.Run(c.state, func(t *testing.T) {
			host, log := hostWithGH(t, `printf '{"headRefOid":"`+headCommit+`","state":"`+c.state+`"}\n'`)

			pr, err := host.PullRequest(t.Context(), pullRequest)

			require.NoError(t, err)
			require.Equal(t, c.merged, pr.Merged())
			require.Equal(t, headCommit, pr.Head().String())
			asked, err := os.ReadFile(log)
			require.NoError(t, err)
			require.Equal(t, "pr view "+pullRequest+" --json state,headRefOid\n", string(asked))
		})
	}
}

func TestPullRequest_WithoutGhNothingIsRead(t *testing.T) {
	host, _ := hostWithGH(t, "")

	_, err := host.PullRequest(t.Context(), pullRequest)

	require.ErrorContains(t, err, "gh is not installed")
}

func TestPullRequest_AnAnswerThatIsNotTheStateIsAnError(t *testing.T) {
	for name, script := range map[string]string{
		"not json":       "echo 'Welcome to GitHub CLI'\n",
		"no state":       `printf '{"headRefOid":"` + headCommit + `"}\n'`,
		"no head commit": `printf '{"state":"MERGED"}\n'`,
	} {
		t.Run(name, func(t *testing.T) {
			host, _ := hostWithGH(t, script)

			pr, err := host.PullRequest(t.Context(), pullRequest)

			require.Error(t, err)
			require.False(t, pr.Merged())
		})
	}
}

func TestPullRequest_AFailingGhIsAnErrorThatNeverCarriesAToken(t *testing.T) {
	host, _ := hostWithGH(t, "echo 'error connecting to api.github.com token ghp_abcdefghijklmnopqrstuvwxyz0123456789' >&2\nexit 1\n")

	pr, err := host.PullRequest(t.Context(), pullRequest)

	require.ErrorContains(t, err, "error connecting to api.github.com")
	require.NotContains(t, err.Error(), "ghp_abcdefghijklmnopqrstuvwxyz0123456789")
	require.False(t, pr.Merged())
}
