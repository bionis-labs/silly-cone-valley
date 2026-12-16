package diaglog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/diaglog"
)

func TestRecord_AppendsOneJsonLinePerEventAndKeepsTheFilePrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "limits.jsonl")
	log, err := diaglog.New(path, 10)
	require.NoError(t, err)

	require.NoError(t, log.Record("usage_limit", "session limit", `{"a":1}`))
	require.NoError(t, log.Record("usage_limit", "again", `{"b":2}`))

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	require.Len(t, lines, 2)
	require.Contains(t, lines[0], `"kind":"usage_limit"`)
	require.Contains(t, lines[0], `"raw":"{\"a\":1}"`)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestRecord_StopsAfterTheNumberOfEntriesItWasToldToKeep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.jsonl")
	log, err := diaglog.New(path, 2)
	require.NoError(t, err)

	for range 5 {
		require.NoError(t, log.Record("k", "d", "r"))
	}

	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Len(t, strings.Split(strings.TrimSpace(string(raw)), "\n"), 2)
}

func TestNew_RefusesARelativePath(t *testing.T) {
	_, err := diaglog.New("limits.jsonl", 1)

	require.Error(t, err)
}
