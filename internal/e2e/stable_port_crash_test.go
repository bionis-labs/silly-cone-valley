package e2e_test

import (
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

func TestStablePort_AfterACrashOpenDoesNotPrintTheStaleAddressAndTheNextStartReplacesTheFiles(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	first := startRememberingEngine(t, root, home)
	staleToken := tokenOfEngine(t, root)
	first.crash()
	require.Equal(t, staleToken, tokenOfEngine(t, root), "a killed engine leaves its files behind")

	open := exec.Command(engineBinary, "open")
	open.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SCV_ROOT=" + root}
	out, err := open.CombinedOutput()
	require.Error(t, err)
	require.NotContains(t, string(out), staleToken)

	startRememberingEngine(t, root, home)

	require.NotEqual(t, staleToken, tokenOfEngine(t, root))
}

func TestStablePort_AStartClearsTheFilesOfACrashedEngineBeforeAnythingElseCanFail(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs the engine")
	}
	root, home := newRoot(t)
	first := startRememberingEngine(t, root, home)
	first.crash()
	dir, err := enginerun.Open(root + "/run")
	require.NoError(t, err)
	_, err = dir.ReadInfo()
	require.NoError(t, err, "a killed engine leaves engine.json behind")
	held, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer held.Close()

	serve := exec.Command(engineBinary, "serve")
	serve.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SCV_ROOT=" + root, "SCV_PORT=" + strconv.Itoa(held.Addr().(*net.TCPAddr).Port)}
	out, err := serve.CombinedOutput()

	require.Error(t, err, "the start fails at the listen, after the lock and the clear: %s", out)
	_, err = dir.ReadInfo()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
	_, err = dir.ReadToken()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}
