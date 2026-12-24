package githost_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenIssues_ReadsTheOpenIssuesOfOneRepository(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "issues.json"), `[{"number":12,"title":"Login breaks","body":"Steps\r\nhere","labels":[{"name":"bug"}],"author":{"login":"stranger"},"updatedAt":"2026-12-24T10:00:00Z"}]`, 0o644)
	host, log := hostWithGH(t, shellEmit+"emit '"+filepath.Join(dir, "issues.json")+"'\n")

	issues, err := host.OpenIssues(t.Context(), "o/r")

	require.NoError(t, err)
	require.Len(t, issues, 1)
	require.Equal(t, "https://github.com/o/r/issues/12", issues[0].Ref.Address())
	require.Equal(t, "Steps\nhere", issues[0].Body)
	require.Equal(t, []string{"bug"}, issues[0].Labels)
	require.Equal(t, "stranger", issues[0].Author)
	calls, err := os.ReadFile(log)
	require.NoError(t, err)
	require.Equal(t, "issue list --repo o/r --state open --limit 100 --json number,title,body,labels,author,updatedAt\n", string(calls))
}

func TestOpenIssues_EachFailureIsOneSentence(t *testing.T) {
	for script, want := range map[string]string{
		"": "gh is not installed, so no issue can be read. Install it and try again.",
		"echo 'To get started with GitHub CLI, please run:  gh auth login' >&2; exit 4": "gh is not signed in to GitHub. Run gh auth login and try again.",
		"echo \"the 'o/r' repository has disabled issues\" >&2; exit 1":                 "Issues are turned off on o/r.",
		"echo 'error connecting to api.github.com' >&2; exit 1":                         "GitHub cannot be reached. Check the network and try again.",
		"echo 'GraphQL: Could not resolve to a Repository' >&2; exit 1":                 "The issues of o/r could not be read. Check that gh can see the repository.",
		"echo 'not json'": "The issues of o/r could not be read. Check that gh can see the repository.",
	} {
		host, _ := hostWithGH(t, script)

		_, err := host.OpenIssues(t.Context(), "o/r")

		require.EqualError(t, err, want, script)
	}
}
