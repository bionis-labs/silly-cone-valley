package e2e_test

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginerun"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakebin"
)

const (
	enginePackage = "github.com/bionis-labs/silly-cone-valley/cmd/scvd"
	patience      = 20 * time.Second
)

var (
	engineBinary string
	fakeBinary   string
)

func TestMain(m *testing.M) {
	os.Exit(execute(m))
}

func execute(m *testing.M) int {
	if err := os.Setenv("GIT_CONFIG_GLOBAL", "/dev/null"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	dir, err := os.MkdirTemp("", "scv-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	engineBinary = filepath.Join(dir, "scvd")
	if out, err := exec.Command("go", "build", "-o", engineBinary, enginePackage).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build the engine: %v\n%s", err, out)
		return 1
	}
	path, cleanup, err := fakebin.Build()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()
	fakeBinary = path
	return m.Run()
}

type engine struct {
	t      *testing.T
	root   string
	home   string
	cmd    *exec.Cmd
	exited chan error
	done   atomic.Bool
	*client
}

func newRoot(t *testing.T) (root, home string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	home = filepath.Join(base, "home")
	require.NoError(t, os.MkdirAll(home, 0o700))
	return filepath.Join(base, "root"), home
}

const missingBinary = "/nonexistent/scv-e2e-no-such-agent"

func startEngine(t *testing.T, root, home string) *engine {
	t.Helper()
	return startEngineWith(t, root, home, []string{"SCV_CLAUDE_BIN=" + fakeBinary})
}

func startEngineWith(t *testing.T, root, home string, extra []string) *engine {
	t.Helper()
	e := &engine{t: t, root: root, home: home, exited: make(chan error, 1)}
	e.cmd = exec.Command(engineBinary, "serve")
	e.cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "SCV_ROOT=" + root, "SCV_LOG_LEVEL=debug", "SCV_STANDUP_AT=off", "SCV_TEAM=full", "SCV_PORT=0", "SCV_CODEX_BIN=" + missingBinary, "SCV_ANTIGRAVITY_BIN=" + missingBinary}, extra...)
	var log bytes.Buffer
	e.cmd.Stderr = &log
	require.NoError(t, e.cmd.Start())
	go func() {
		err := e.cmd.Wait()
		e.done.Store(true)
		e.exited <- err
	}()
	t.Cleanup(func() {
		if t.Failed() && !e.done.Load() && e.client != nil {
			t.Logf("desk: %s", e.peek("/api/v1/snapshot/desk"))
		}
		if !e.done.Load() {
			_ = e.cmd.Process.Kill()
			<-e.exited
		}
		if t.Failed() {
			t.Logf("engine log:\n%s", log.String())
		}
	})
	e.connect()
	return e
}

func (e *engine) connect() {
	e.t.Helper()
	dir, err := enginerun.Open(filepath.Join(e.root, "run"))
	require.NoError(e.t, err)
	var info enginerun.Info
	eventually.Until(e.t, func() bool {
		info, err = dir.ReadInfo()
		return err == nil && info.PID == e.cmd.Process.Pid
	}, patience, 20*time.Millisecond)
	token, err := dir.ReadToken()
	require.NoError(e.t, err)
	e.client = newClient(e.t, fmt.Sprintf("http://127.0.0.1:%d", info.Port), fmt.Sprintf("e2e-%d", e.cmd.Process.Pid), token, patience)
}

type runView struct {
	ID        string     `json:"id"`
	PersonaID string     `json:"persona_id"`
	State     string     `json:"state"`
	Waiting   bool       `json:"waiting"`
	Running   bool       `json:"turn_running"`
	Workspace string     `json:"workspace"`
	Confined  bool       `json:"confined"`
	Turns     int        `json:"turns"`
	Approvals []approval `json:"approvals"`
}

type approval struct {
	ID    string `json:"id"`
	Tool  string `json:"tool"`
	Tier  string `json:"tier"`
	Input string `json:"input"`
	Hash  string `json:"hash"`
}

type deskView struct {
	Runs       []runView `json:"runs"`
	LanePaused bool      `json:"lane_paused"`
}

func (e *engine) desk() deskView {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/desk", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var d deskView
	require.NoError(e.t, json.Unmarshal(body, &d))
	return d
}

func (e *engine) allRuns() []runView {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/runs?limit=200", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Runs []runView `json:"runs"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	return page.Runs
}

func (e *engine) runOf(id string) runView {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Run runView `json:"run"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	return page.Run
}

func (e *engine) eventTypes(id string) []string {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1000", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Events []struct {
			Type string `json:"type"`
			Data struct {
				Reason string `json:"reason"`
			} `json:"data"`
		} `json:"events"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	var types []string
	for _, ev := range page.Events {
		types = append(types, ev.Type+" "+ev.Data.Reason)
	}
	return types
}

func (e *engine) await(what string, ok func() bool) {
	e.t.Helper()
	eventually.Until(e.t, ok, patience, 25*time.Millisecond, what)
}

func (e *engine) turns(id string) int {
	e.t.Helper()
	return e.runOf(id).Turns
}

func (e *engine) terminate() error {
	e.t.Helper()
	require.NoError(e.t, e.cmd.Process.Signal(syscall.SIGTERM))
	select {
	case err := <-e.exited:
		return err
	case <-time.After(40 * time.Second):
		e.t.Fatal("the engine did not stop within 40 seconds")
		return nil
	}
}

func (e *engine) crash() {
	e.t.Helper()
	require.NoError(e.t, e.cmd.Process.Kill())
	<-e.exited
}

func (e *engine) replies(id string) []string {
	e.t.Helper()
	status, body := e.do(http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1000", "", false)
	require.Equal(e.t, http.StatusOK, status, string(body))
	var page struct {
		Events []struct {
			Type string `json:"type"`
			Data struct {
				Role string `json:"role"`
				Text string `json:"text"`
			} `json:"data"`
		} `json:"events"`
	}
	require.NoError(e.t, json.Unmarshal(body, &page))
	var texts []string
	for _, ev := range page.Events {
		if ev.Type == "run.message" && ev.Data.Role == "assistant" {
			texts = append(texts, ev.Data.Text)
		}
	}
	return texts
}
