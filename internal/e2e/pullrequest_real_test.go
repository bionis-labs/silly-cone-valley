package e2e_test

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
)

func TestRealGH_PullRequestReadsTheStateAndHeadOfAMergedPullRequest(t *testing.T) {
	t.Parallel()
	if os.Getenv(realNetworkGate) != "1" {
		t.Skipf("set %s=1 to read a merged pull request with your gh login", realNetworkGate)
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		t.Skip("gh is not installed")
	}
	if err := exec.CommandContext(t.Context(), gh, "auth", "status").Run(); err != nil {
		t.Skip("gh is not signed in")
	}
	repo := "bionis-labs/silly-cone-valley"
	out, err := exec.CommandContext(t.Context(), gh, "pr", "list", "--repo", repo, "--state", "merged", "--limit", "1", "--json", "url,headRefOid").Output()
	require.NoError(t, err)
	var listed []struct {
		URL  string `json:"url"`
		Head string `json:"headRefOid"`
	}
	require.NoError(t, json.Unmarshal(out, &listed))
	if len(listed) == 0 {
		t.Skipf("%s has no merged pull request", repo)
	}
	host, err := githost.New(filepath.Join(t.TempDir(), "scratch"), os.Environ())
	require.NoError(t, err)

	pr, err := host.PullRequest(t.Context(), listed[0].URL)

	require.NoError(t, err)
	t.Logf("%s: merged %t at %s", listed[0].URL, pr.Merged(), pr.Head())
	require.True(t, pr.Merged())
	require.Equal(t, listed[0].Head, pr.Head().String())
}
