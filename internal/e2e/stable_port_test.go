package e2e_test

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

func portOfEngine(t *testing.T, root string) int {
	t.Helper()
	dir, err := enginerun.Open(filepath.Join(root, "run"))
	require.NoError(t, err)
	info, err := dir.ReadInfo()
	require.NoError(t, err)
	return info.Port
}

func tokenOfEngine(t *testing.T, root string) string {
	t.Helper()
	dir, err := enginerun.Open(filepath.Join(root, "run"))
	require.NoError(t, err)
	token, err := dir.ReadToken()
	require.NoError(t, err)
	return token
}

func startRememberingEngine(t *testing.T, root, home string) *engine {
	t.Helper()
	return startEngineWith(t, root, home, []string{"SCV_CLAUDE_BIN=" + fakeBinary, "SCV_PORT="})
}

func TestStablePort_TheNextStartOfTheSameFolderListensOnTheSamePortWithAFreshToken(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	first := startRememberingEngine(t, root, home)
	port := portOfEngine(t, root)
	firstToken := tokenOfEngine(t, root)
	_ = first.desk()
	require.NoError(t, first.terminate())

	second := startRememberingEngine(t, root, home)

	require.Equal(t, port, portOfEngine(t, root))
	require.NotEqual(t, firstToken, tokenOfEngine(t, root), "the port is stable and the token is not")
	_ = second.desk()
}

func TestStablePort_ABusyRememberedPortFallsBackAndTheFileFollows(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	first := startRememberingEngine(t, root, home)
	port := portOfEngine(t, root)
	require.NoError(t, first.terminate())
	squatter, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	require.NoError(t, err)
	defer squatter.Close()

	second := startRememberingEngine(t, root, home)

	got := portOfEngine(t, root)
	require.NotEqual(t, port, got)
	_ = second.desk()
	remembered, err := os.ReadFile(filepath.Join(root, "run", "port"))
	require.NoError(t, err)
	require.Equal(t, strconv.Itoa(got), string(remembered))
}
