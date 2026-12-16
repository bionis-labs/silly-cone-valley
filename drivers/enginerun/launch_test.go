package enginerun_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
)

const fakeEngineEnv = "SCV_TEST_FAKE_ENGINE_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(fakeEngineEnv); dir != "" {
		runFakeEngine(dir)
		return
	}
	os.Exit(m.Run())
}

func runFakeEngine(dir string) {
	run, err := enginerun.Open(dir)
	if err != nil {
		os.Exit(2)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(2)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/hello", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.MarshalWrite(w, map[string]string{"protocol": "1.0.0"})
	})
	if _, err := run.Lock(); err != nil {
		os.Exit(3)
	}
	_ = run.WriteToken("fake-token")
	_ = run.WriteInfo(enginerun.Info{PID: os.Getpid(), Port: ln.Addr().(*net.TCPAddr).Port, Version: "fake", StartedAt: time.Now().UTC()})
	_ = http.Serve(ln, mux)
}

func newLauncher(t *testing.T) enginerun.Launcher {
	t.Helper()
	root := t.TempDir()
	dir, err := enginerun.Open(filepath.Join(root, "run"))
	require.NoError(t, err)
	return enginerun.Launcher{
		Dir:        dir,
		Executable: os.Args[0],
		Env:        append(os.Environ(), fakeEngineEnv+"="+filepath.Join(root, "run")),
		LogPath:    filepath.Join(root, "logs", "engine.log"),
		Logger:     slog.New(slog.DiscardHandler),
	}
}

func stopEngine(t *testing.T, dir enginerun.Dir) {
	t.Helper()
	info, err := dir.ReadInfo()
	if err != nil {
		return
	}
	if p, err := os.FindProcess(info.PID); err == nil {
		_ = p.Signal(syscall.SIGKILL)
	}
}

func TestEnsure_StartsAnEngineWhenNoneIsRunning(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })

	url, err := l.Ensure(t.Context())

	require.NoError(t, err)
	require.True(t, strings.HasPrefix(url, "http://127.0.0.1:"), url)
	require.True(t, strings.HasSuffix(url, "/#t=fake-token"), url)
	_, err = os.Stat(l.LogPath)
	require.NoError(t, err)
}

func TestEnsure_AdoptsARunningEngineWithoutStartingAnother(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	first, err := l.Ensure(t.Context())
	require.NoError(t, err)
	before, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	l.Executable = filepath.Join(t.TempDir(), "does-not-exist")

	second, err := l.Ensure(t.Context())

	require.NoError(t, err)
	require.Equal(t, first, second)
	after, err := l.Dir.ReadInfo()
	require.NoError(t, err)
	require.Equal(t, before.PID, after.PID)
}

func TestEnsure_ACancelledContextNeverStartsAnEngine(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := l.Ensure(ctx)

	require.ErrorIs(t, err, context.Canceled)
	_, infoErr := l.Dir.ReadInfo()
	require.Error(t, infoErr, "a restart that races the quit must not leave an engine behind")
	running, err := l.Dir.Running()
	require.NoError(t, err)
	require.False(t, running)
}

func TestCurrent_FindsARunningEngineAndNeverStartsOne(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	_, err := l.Current(t.Context())
	require.ErrorIs(t, err, enginerun.ErrNoEngine)
	_, statErr := l.Dir.ReadInfo()
	require.Error(t, statErr, "looking never starts an engine")
	started, err := l.Ensure(t.Context())
	require.NoError(t, err)

	found, err := l.Current(t.Context())

	require.NoError(t, err)
	require.Equal(t, started, found)
}

func TestEnsure_IgnoresAStaleEngineFile(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	require.NoError(t, l.Dir.WriteInfo(enginerun.Info{PID: 1, Port: 1}))
	require.NoError(t, l.Dir.WriteToken("stale"))

	url, err := l.Ensure(t.Context())

	require.NoError(t, err)
	require.True(t, strings.HasSuffix(url, "/#t=fake-token"), url)
}

func TestEnsure_ReportsAnExecutableThatCannotStart(t *testing.T) {
	l := newLauncher(t)
	l.Executable = filepath.Join(t.TempDir(), "missing")

	_, err := l.Ensure(t.Context())

	require.ErrorContains(t, err, "enginerun: start")
}

func TestEnsure_FailsFastWhenTheEngineExitsEarly(t *testing.T) {
	l := newLauncher(t)
	if runtime.GOOS == "windows" {
		t.Skip("needs a unix true binary")
	}
	l.Executable = "/usr/bin/true"

	started := time.Now()
	_, err := l.Ensure(t.Context())

	require.ErrorContains(t, err, "exited before it was ready")
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestEnsure_GivesUpWhenARunningEngineNeverAnswers(t *testing.T) {
	l := newLauncher(t)
	lock, err := l.Dir.Lock()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, lock.Release()) })
	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()

	_, err = l.Ensure(ctx)

	require.ErrorContains(t, err, "did not become ready")
}

func TestEnsure_WaitsForADrainingEngineToLeaveThenStartsANewOne(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	lock, err := l.Dir.Lock()
	require.NoError(t, err)
	time.AfterFunc(400*time.Millisecond, func() { _ = lock.Release() })
	started := time.Now()

	url, err := l.Ensure(t.Context())

	require.NoError(t, err)
	require.GreaterOrEqual(t, time.Since(started), 400*time.Millisecond)
	require.True(t, strings.HasSuffix(url, "/#t=fake-token"), url)
}

func TestEnsure_IgnoresAnotherServerOnTheStalePort(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	impostor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.MarshalWrite(w, map[string]string{"protocol": "1.0.0"})
	}))
	t.Cleanup(impostor.Close)
	port := impostor.Listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Dir.WriteInfo(enginerun.Info{PID: os.Getpid(), Port: port}))
	require.NoError(t, l.Dir.WriteToken("stale"))

	url, err := l.Ensure(t.Context())

	require.NoError(t, err)
	require.True(t, strings.HasSuffix(url, "/#t=fake-token"), url)
	require.NotContains(t, url, fmt.Sprintf(":%d/", port))
}

func TestStop_EndsTheRunningEngineAndWaitsForItToLeave(t *testing.T) {
	l := newLauncher(t)
	t.Cleanup(func() { stopEngine(t, l.Dir) })
	_, err := l.Ensure(t.Context())
	require.NoError(t, err)

	require.NoError(t, l.Dir.Stop(t.Context()))

	running, err := l.Dir.Running()
	require.NoError(t, err)
	require.False(t, running)
}

func TestStop_ReportsWhenNoEngineIsRunningAndClearsStaleFiles(t *testing.T) {
	l := newLauncher(t)
	require.NoError(t, l.Dir.WriteInfo(enginerun.Info{PID: os.Getpid(), Port: 1}))
	require.NoError(t, l.Dir.WriteToken("stale"))

	err := l.Dir.Stop(t.Context())

	require.ErrorIs(t, err, enginerun.ErrNotRunning)
	_, err = l.Dir.ReadInfo()
	require.ErrorIs(t, err, enginerun.ErrNotRunning)
}
