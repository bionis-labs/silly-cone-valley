package codexcli

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func realRuntime(t *testing.T) *Runtime {
	t.Helper()
	if os.Getenv("SCV_REAL_CODEX") != "1" {
		t.Skip("set SCV_REAL_CODEX=1 to run a few short turns on the installed codex")
	}
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	return New(Options{Binary: "codex", Env: os.Environ(), Home: t.TempDir(), AuthFrom: filepath.Join(home, ".codex")})
}

func realTurn(t *testing.T, s run.Session, text string) []run.Event {
	t.Helper()
	require.NoError(t, s.Send(t.Context(), text))
	deadline := time.After(3 * time.Minute)
	var got []run.Event
	for {
		select {
		case e := <-s.Events():
			got = append(got, e)
			if _, ok := e.(run.TurnCompleted); ok {
				return got
			}
		case <-deadline:
			t.Fatalf("the turn did not end; saw %#v", got)
		}
	}
}

func answerOf(events []run.Event) string {
	var last string
	for _, e := range events {
		if m, ok := e.(run.Message); ok {
			last = m.Text
		}
	}
	return last
}

func TestReal_ACodexSessionAnswersRunsAShellCommandThroughTheControllerAndResumes(t *testing.T) {
	runtime := realRuntime(t)
	controller := &scripted{verdict: run.VerdictLeftToRuntime, allow: true}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("PINEAPPLE"), 0o600))
	spec := run.SessionSpec{ID: "real-1", Session: "real-conv", Dir: dir, Regular: true, Controller: controller, Prompt: "Answer in one short line."}
	s, err := runtime.Start(t.Context(), spec)
	require.NoError(t, err)

	first := realTurn(t, s, "Run the shell command `cat marker.txt` and tell me what it printed.")

	require.Contains(t, strings.ToUpper(answerOf(first)), "PINEAPPLE")
	require.NotEmpty(t, controller.seen)
	require.Equal(t, "Bash", controller.seen[0].Tool)
	require.Contains(t, string(controller.seen[0].Input), "cat marker.txt")
	var usage run.Usage
	for _, e := range first {
		if u, ok := e.(run.Usage); ok {
			usage = u
		}
	}
	require.Positive(t, usage.Input+usage.CacheRead)
	_, _ = s.Stop(context.Background(), 5*time.Second)

	spec.ID, spec.Resume = "real-2", true
	again, err := runtime.Start(t.Context(), spec)
	require.NoError(t, err)
	defer func() { _, _ = again.Stop(context.Background(), 5*time.Second) }()
	second := realTurn(t, again, "What word was in marker.txt? One word.")
	require.Contains(t, strings.ToUpper(answerOf(second)), "PINEAPPLE")
}

func TestReal_ACodexSessionReachesTheEnginesGatewayThroughTheFlags(t *testing.T) {
	runtime := realRuntime(t)
	var called bool
	var authorization string
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called, authorization = true, r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer gateway.Close()
	controller := &scripted{verdict: run.VerdictAllow}
	config := `{"mcpServers":{"scv":{"type":"http","url":"` + gateway.URL + `/mcp"}}}`
	s, err := runtime.Start(t.Context(), run.SessionSpec{ID: "real-gw", Session: "real-gw-conv", Dir: t.TempDir(), Regular: true, Controller: controller, MCPConfig: config, Env: []string{"SCV_MCP_TOKEN=secret-token"}})
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), 5*time.Second) }()

	realTurn(t, s, "Say hello in one word.")

	require.True(t, called, "codex never contacted the gateway given by the flags")
	require.Equal(t, "Bearer secret-token", authorization)
}

func TestReal_TheInstalledCodexIsInspectedAndListsItsModelsAndAnEffortIsAccepted(t *testing.T) {
	runtime := realRuntime(t)
	runtime.probeDir = t.TempDir()

	probe := runtime.Inspect(t.Context())
	models, err := runtime.Models(t.Context())

	require.False(t, probe.Missing)
	require.Equal(t, domain.SignedIn, probe.SignIn)
	require.NoError(t, err)
	require.NotEmpty(t, models)
	var defaults int
	for _, m := range models {
		if m.Default {
			defaults++
		}
		require.NotEmpty(t, m.Efforts)
	}
	require.Equal(t, 1, defaults)

	s, err := runtime.Start(t.Context(), run.SessionSpec{ID: "real-fx", Session: "real-fx-conv", Dir: t.TempDir(), Regular: true, Controller: &scripted{verdict: run.VerdictAllow}})
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), 5*time.Second) }()
	events := realTurn(t, s, "Reply with the single word ready.")
	require.Contains(t, strings.ToLower(answerOf(events)), "ready")
}
