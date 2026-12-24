package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestToolCompleted_ThePreviewKeepsTheStartOfTheOutputAndHidesWhatLooksLikeASecret(t *testing.T) {
	run := mustRun(t)
	cases := map[string]string{
		"plain output stays":    "3 files changed",
		"a GitHub token":        "github_pat_11AC32YFA0LWEoABCDEFGHIJKLMNOP",
		"an assignment":         "API_KEY=abc123 next",
		"a bearer header":       "Authorization: Bearer abcdefghijklmnopqrstuvwx",
		"a private key block":   "-----BEGIN PRIVATE KEY-----\nMIIEvQ\n-----END PRIVATE KEY-----",
		"an environment secret": "GITHUB_TOKEN: ghp_abcdefghijklmnopqrstuvwxyz0123",
	}
	got := map[string]string{}
	for name, output := range cases {
		got[name] = run.ToolCompleted("t1", false, len(output), output, at).Preview
	}
	require.Equal(t, "3 files changed", got["plain output stays"])
	require.Equal(t, "[secret]", got["a GitHub token"])
	require.Equal(t, "API_KEY=[secret] next", got["an assignment"])
	require.Equal(t, "Authorization: Bearer [secret]", got["a bearer header"])
	require.Equal(t, "[private key]", got["a private key block"])
	require.Equal(t, "GITHUB_TOKEN: [secret]", got["an environment secret"])
	long := run.ToolCompleted("t1", false, 5000, string(make([]byte, 5000)), at).Preview
	require.LessOrEqual(t, len(long), 2048+len("…"))
}

func TestScheduleSample_HidesSecretsWrittenAsJSON(t *testing.T) {
	for line, want := range map[string]string{
		`{"password":"hunter2 abc","n":1}`:           `{"password":"[secret]","n":1}`,
		`{"apiKey": "a\"b","ok":true}`:               `{"apiKey": "[secret]","ok":true}`,
		`{"x-api-key":"abc"}`:                        `{"x-api-key":"[secret]"}`,
		`{"access_token": "abc","level":"error"}`:    `{"access_token": "[secret]","level":"error"}`,
		`{"authorization":"Basic dXNlcjpwYXNz"}`:     `{"authorization":"[secret]"}`,
		`{"body":"{\"password\":\"abc\"}","code":5}`: `{"body":"{\"password\":"[secret]"}","code":5}`,
		`{'password': 'abc', 'code': 5}`:             `{'password': "[secret]", 'code': 5}`,
		`{"password":"cut in the mid`:                `{"password":"[secret]"`,
		`{"max_tokens":4096,"level":"error"}`:        `{"max_tokens":4096,"level":"error"}`,
	} {
		require.Equal(t, want, domain.ScheduleSample(line, 300), line)
	}
}
