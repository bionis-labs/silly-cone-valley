package main

import (
	"context"
	"encoding/json/v2"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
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

type scratchShell struct {
	wired shell
	dir   enginerun.Dir
}

func newScratchShell(t *testing.T) scratchShell {
	t.Helper()
	root := t.TempDir()
	cfg, err := config.Load(func(name string) string {
		return map[string]string{"HOME": root, "SCV_ROOT": filepath.Join(root, "scv")}[name]
	})
	require.NoError(t, err)
	runDir := filepath.Join(root, "run")
	t.Setenv(fakeEngineEnv, runDir)
	dir, err := enginerun.Open(runDir)
	require.NoError(t, err)
	wired := newShell(cfg, dir, os.Args[0], slog.New(slog.DiscardHandler))
	t.Cleanup(func() { stopEngine(dir) })
	return scratchShell{wired: wired, dir: dir}
}

func stopEngine(dir enginerun.Dir) {
	if info, err := dir.ReadInfo(); err == nil {
		if p, err := os.FindProcess(info.PID); err == nil {
			_ = p.Signal(syscall.SIGKILL)
		}
	}
}

func TestNewShell_ConnectStartsTheEngineAndOpensItsAddress(t *testing.T) {
	s := newScratchShell(t)

	address, err := s.wired.options.Connect(t.Context())

	require.NoError(t, err)
	require.True(t, strings.HasSuffix(address, "/#t=fake-token"), address)
}

func TestNewShell_TheWindowFollowsAnEngineThatDiedToItsRestart(t *testing.T) {
	s := newScratchShell(t)
	address, err := s.wired.options.Connect(t.Context())
	require.NoError(t, err)
	info, err := s.dir.ReadInfo()
	require.NoError(t, err)
	process, err := os.FindProcess(info.PID)
	require.NoError(t, err)
	require.NoError(t, process.Signal(syscall.SIGKILL))
	ctx, stop := context.WithTimeout(t.Context(), 40*time.Second)
	defer stop()
	shown := make(chan string, 1)

	go s.wired.options.Follow(ctx, address, func(url string) { shown <- url })

	select {
	case <-shown:
	case <-ctx.Done():
		t.Fatal("the window never followed the engine to its restart")
	}
	again, err := s.dir.ReadInfo()
	require.NoError(t, err)
	require.NotEqual(t, info.PID, again.PID)
}

func TestNewShell_TheWindowIsGivenTheWatcherAndTheEngineCalls(t *testing.T) {
	s := newScratchShell(t)

	require.NotNil(t, s.wired.options.Watch)
	require.NotNil(t, s.wired.options.Connect)
	require.NotNil(t, s.wired.options.Follow)
	require.NotNil(t, s.wired.options.Quit)
	require.Equal(t, os.Args[0], s.wired.launcher.Executable)
}
