package enginerun_test

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

func squatter(t *testing.T, onHello func()) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onHello != nil {
			onHello()
		}
		fmt.Fprint(w, `{"protocol":"1.0.0"}`)
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port
}

func plantStaleFiles(t *testing.T, dir enginerun.Dir, port int) {
	t.Helper()
	require.NoError(t, dir.WriteToken("stale-token"))
	require.NoError(t, dir.WriteInfo(enginerun.Info{PID: 999999, Port: port}))
}

func TestPublished_WithoutTheLockHeldStaleFilesAreNeverHandedOut(t *testing.T) {
	dir, _ := newDir(t)
	plantStaleFiles(t, dir, 51111)

	_, _, err := dir.Published(nil)

	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}

func TestPublished_ARunningEngineGivesItsAddressAndToken(t *testing.T) {
	dir, _ := newDir(t)
	lock, err := dir.Lock()
	require.NoError(t, err)
	defer lock.Release()
	plantStaleFiles(t, dir, 51111)

	info, token, err := dir.Published(func(enginerun.Info) bool { return true })

	require.NoError(t, err)
	require.Equal(t, 51111, info.Port)
	require.Equal(t, "stale-token", token)
}

func TestPublished_AStalePortIsNotPairedWithAFreshToken(t *testing.T) {
	dir, _ := newDir(t)
	lock, err := dir.Lock()
	require.NoError(t, err)
	defer lock.Release()
	var port int
	port = squatter(t, func() {
		require.NoError(t, dir.WriteToken("LIVE-TOKEN-OF-THE-NEW-ENGINE"))
		require.NoError(t, dir.WriteInfo(enginerun.Info{PID: 1, Port: port + 1}))
	})
	plantStaleFiles(t, dir, port)

	_, token, err := dir.Published(func(info enginerun.Info) bool {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/v1/hello", info.Port))
		require.NoError(t, err)
		resp.Body.Close()
		return true
	})

	require.ErrorIs(t, err, enginerun.ErrNotRunning)
	require.Empty(t, token)
}

func TestFollow_ASquatterOnTheStalePortOfACrashedEngineDoesNotKeepTheWindow(t *testing.T) {
	dir, _ := newDir(t)
	plantStaleFiles(t, dir, squatter(t, nil))
	var logs strings.Builder
	l := enginerun.Launcher{Dir: dir, Executable: "/nonexistent", LogPath: filepath.Join(t.TempDir(), "engine.log"), Logger: slog.New(slog.NewTextHandler(&logs, nil)), FollowEvery: 20 * time.Millisecond}
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var shown []string

	l.Follow(ctx, "http://127.0.0.1:1/#t=stale-token", func(url string) { shown = append(shown, url) })

	require.Contains(t, logs.String(), "could not be restarted", "with no engine holding the lock the launcher goes to restart it instead of trusting the answer on the stale port")
	require.Empty(t, shown)
}
