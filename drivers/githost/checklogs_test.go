package githost_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const failedJSON = `{"state":"OPEN","statusCheckRollup":[` +
	`{"name":"lint","conclusion":"SUCCESS","detailsUrl":"https://github.com/o/r/actions/runs/1/job/10"},` +
	`{"name":"test","conclusion":"FAILURE","detailsUrl":"https://github.com/o/r/actions/runs/1/job/11"},` +
	`{"context":"ci/legacy","state":"FAILURE","targetUrl":"https://ci.invalid/1"},` +
	`{"name":"elsewhere","conclusion":"FAILURE","detailsUrl":"https://github.com/other/repo/actions/runs/1/job/12"},` +
	`{"name":"broken","conclusion":"FAILURE","detailsUrl":"https://github.com/o/r/actions/runs/1/job/13"},` +
	`{"name":"e2e","conclusion":"TIMED_OUT","detailsUrl":"https://github.com/o/r/actions/runs/1/job/14"},` +
	`{"name":"fourth","conclusion":"FAILURE","detailsUrl":"https://github.com/o/r/actions/runs/1/job/15"}]}`

func TestPullRequestChecks_ReadsTheLogsOfAtMostThreeFailedActionsJobsAndAFailedReadIsNoLog(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "view.json"), failedJSON, 0o644)
	host, _ := hostWithGH(t, shellEmit+"echo \"$@\" >> '"+filepath.Join(dir, "calls")+"'\ncase \"$1 $2\" in\n'pr view') emit '"+filepath.Join(dir, "view.json")+"' ;;\n'run view') [ \"$4\" = 13 ] && exit 1\nprintf 'test\\tRun\\t2026-12-24T10:00:00Z boom %s\\n' \"$4\" ;;\nesac\n")

	failed, err := host.PullRequestChecks(t.Context(), pullRequest)

	require.NoError(t, err)
	logs := map[string]string{}
	for _, c := range failed {
		logs[c.Name] = c.Log
	}
	require.Equal(t, map[string]string{"lint": "", "test": "boom 11", "ci/legacy": "", "elsewhere": "", "broken": "", "e2e": "boom 14", "fourth": ""}, logs)
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	require.NoError(t, err)
	require.Contains(t, string(calls), "run view --job 11 --repo o/r --log-failed\n")
	require.NotContains(t, string(calls), "--job 15")
}
