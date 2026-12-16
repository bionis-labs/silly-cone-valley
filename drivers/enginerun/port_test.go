package enginerun_test

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

var remember = enginerun.PortChoice{Remember: true}

func portOf(ln net.Listener) int { return ln.Addr().(*net.TCPAddr).Port }

func listen(t *testing.T, dir enginerun.Dir, choice enginerun.PortChoice) net.Listener {
	t.Helper()
	ln, err := dir.Listen(t.Context(), choice, slog.New(slog.DiscardHandler))
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	return ln
}

func readPortFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path, "port"))
	require.NoError(t, err)
	return string(data)
}

func TestListen_ReusesTheRememberedPortAtTheNextStart(t *testing.T) {
	dir, path := newDir(t)
	first := listen(t, dir, remember)
	want := portOf(first)
	require.Equal(t, strconv.Itoa(want), readPortFile(t, path))
	require.NoError(t, first.Close())

	second := listen(t, dir, remember)

	require.Equal(t, want, portOf(second))
}

func TestListen_ARememberedPortThatIsBusyFallsBackAndIsRewritten(t *testing.T) {
	dir, path := newDir(t)
	first := listen(t, dir, remember)
	busy := portOf(first)

	second := listen(t, dir, remember)

	require.NotEqual(t, busy, portOf(second))
	require.Equal(t, strconv.Itoa(portOf(second)), readPortFile(t, path))
}

func TestListen_AnUnusableFileIsIgnoredAndRewritten(t *testing.T) {
	for name, content := range map[string]string{
		"garbage": "not a port", "empty": "", "below the range": "80", "above the range": "70000",
		"negative": "-5", "zero": "0", "long": "1234567890123456789012345678901234567890",
	} {
		t.Run(name, func(t *testing.T) {
			dir, path := newDir(t)
			require.NoError(t, os.WriteFile(filepath.Join(path, "port"), []byte(content), 0o600))

			ln := listen(t, dir, remember)

			require.GreaterOrEqual(t, portOf(ln), 1024)
			require.Equal(t, strconv.Itoa(portOf(ln)), readPortFile(t, path))
		})
	}
}

func TestListen_AFileThatCannotBeReadOrWrittenNeverStopsTheEngine(t *testing.T) {
	dir, path := newDir(t)
	require.NoError(t, os.Mkdir(filepath.Join(path, "port"), 0o700))

	ln := listen(t, dir, remember)

	require.GreaterOrEqual(t, portOf(ln), 1024)
}

func TestListen_TheFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	dir, path := newDir(t)
	listen(t, dir, remember)

	stat, err := os.Stat(filepath.Join(path, "port"))

	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), stat.Mode().Perm())
}

func TestListen_ARandomPortIsNeverRemembered(t *testing.T) {
	dir, path := newDir(t)
	require.NoError(t, os.WriteFile(filepath.Join(path, "port"), []byte("51999"), 0o600))

	ln := listen(t, dir, enginerun.PortChoice{})

	require.NotZero(t, portOf(ln))
	require.Equal(t, "51999", readPortFile(t, path))
}

func TestListen_AnExplicitPortIsUsedNotRememberedAndNeverFallsBack(t *testing.T) {
	dir, path := newDir(t)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	free := portOf(probe)
	require.NoError(t, probe.Close())

	ln := listen(t, dir, enginerun.PortChoice{Number: free})
	require.Equal(t, free, portOf(ln))
	require.NoFileExists(t, filepath.Join(path, "port"))

	_, err = dir.Listen(t.Context(), enginerun.PortChoice{Number: free}, slog.New(slog.DiscardHandler))
	require.Error(t, err)
}

func TestClear_KeepsTheRememberedPort(t *testing.T) {
	dir, path := newDir(t)
	listen(t, dir, remember)

	require.NoError(t, dir.Clear())

	require.FileExists(t, filepath.Join(path, "port"))
}
