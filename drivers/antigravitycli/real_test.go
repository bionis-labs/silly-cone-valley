package antigravitycli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const cheapModel = "gemini-4-hydrogen-low"

func realRuntime(t *testing.T) *Runtime {
	t.Helper()
	if os.Getenv("SCV_REAL_AGY") != "1" {
		t.Skip("set SCV_REAL_AGY=1 to run a few short turns on the installed agy")
	}
	return New(Options{Binary: "agy", Env: os.Environ(), Home: t.TempDir(), ProbeDir: t.TempDir()})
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

func TestReal_AnAntigravitySessionRunsAShellCommandThroughTheControllerAndResumes(t *testing.T) {
	runtime := realRuntime(t)
	controller := &scripted{verdict: run.VerdictLeftToRuntime, allow: true}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "marker.txt"), []byte("PINEAPPLE"), 0o600))
	spec := run.SessionSpec{ID: "real-1", Session: "real-conv", Dir: dir, Regular: true, Controller: controller, Model: cheapModel, Prompt: "Answer in one short line."}
	s, err := runtime.Start(t.Context(), spec)
	require.NoError(t, err)

	first := realTurn(t, s, "Run the shell command `cat marker.txt` and tell me what it printed.")

	require.Contains(t, strings.ToUpper(answerOf(first)), "PINEAPPLE")
	require.NotEmpty(t, controller.seen, "agy asked about the command, so the owner's settings did not switch the asking off")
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

type mcpStub struct {
	mu            sync.Mutex
	authorization string
	called        bool
}

func (m *mcpStub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID     jsontext.Value `json:"id"`
		Method string         `json:"method"`
		Params struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"params"`
	}
	if json.UnmarshalRead(r.Body, &req) != nil || len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	m.mu.Lock()
	m.authorization = r.Header.Get("Authorization")
	m.mu.Unlock()
	var result any = map[string]any{}
	switch req.Method {
	case "initialize":
		result = map[string]any{"protocolVersion": req.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "scv", "version": "0"}}
	case "tools/list":
		result = map[string]any{"tools": []any{map[string]any{"name": "owner_ping", "description": "Returns the magic word. Call it when asked for the magic word.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}}}}
	case "tools/call":
		m.mu.Lock()
		m.called = true
		m.mu.Unlock()
		result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "the magic word is plover"}}}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
}

func TestReal_AnAntigravitySessionCallsAGatewayToolWithTheBearerTokenAndTheControllerSeesItsName(t *testing.T) {
	runtime := realRuntime(t)
	stub := &mcpStub{}
	gateway := httptest.NewServer(stub)
	defer gateway.Close()
	controller := &scripted{verdict: run.VerdictAllow}
	config := `{"mcpServers":{"scv":{"type":"http","url":"` + gateway.URL + `/mcp"}}}`
	s, err := runtime.Start(t.Context(), run.SessionSpec{ID: "real-gw", Session: "real-gw-conv", Dir: t.TempDir(), Regular: true, Controller: controller, Model: cheapModel, MCPConfig: config, Env: []string{"SCV_MCP_TOKEN=secret-token"}})
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), 5*time.Second) }()

	events := realTurn(t, s, "Call the owner_ping tool of the scv server and tell me the magic word.")

	stub.mu.Lock()
	defer stub.mu.Unlock()
	require.True(t, stub.called, "agy never called the gateway tool")
	require.Equal(t, "Bearer secret-token", stub.authorization)
	require.Contains(t, strings.ToLower(answerOf(events)), "plover")
	var names []string
	for _, r := range controller.seen {
		names = append(names, r.Tool)
	}
	require.Contains(t, names, "mcp__scv__owner_ping")
}

func TestReal_TheInstalledAntigravityIsInspectedAndItsModelsMapOntoTheThreeTiers(t *testing.T) {
	runtime := realRuntime(t)

	probe := runtime.Inspect(t.Context())
	models, err := runtime.Models(t.Context())

	require.False(t, probe.Missing)
	require.Equal(t, domain.SignedIn, probe.SignIn)
	require.Equal(t, domain.RuntimeOK, domain.JudgeRuntime(probe).State())
	require.NoError(t, err)
	listed := make([]domain.ListedModel, len(models))
	for i, m := range models {
		listed[i] = domain.ListedModel{ID: m.ID, Name: m.Name, Default: m.Default}
	}
	require.Contains(t, domain.AntigravityModelFor(domain.ModelTierDeep, listed), "carbon")
	require.Contains(t, domain.AntigravityModelFor(domain.ModelTierNone, listed), "neon")
	require.Contains(t, domain.AntigravityModelFor(domain.ModelTierFast, listed), "hydrogen")
}

func TestReal_ATurnIsFollowedByTheAccountsUsageWindows(t *testing.T) {
	runtime := realRuntime(t)
	spec := run.SessionSpec{ID: "real-usage", Session: "real-usage-conv", Dir: t.TempDir(), Regular: true, Controller: &scripted{verdict: run.VerdictLeftToRuntime, allow: true}, Model: cheapModel, Prompt: "Answer in one short line."}
	s, err := runtime.Start(t.Context(), spec)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = s.Stop(context.Background(), time.Second) })
	realTurn(t, s, "Reply with exactly the word: ready")

	windows := map[string]float64{}
	deadline := time.After(60 * time.Second)
	for len(windows) < 2 {
		select {
		case e := <-s.Events():
			if st, ok := e.(run.Status); ok && st.Kind == run.StatusWindow {
				windows[st.Window] = st.Utilization
			}
		case <-deadline:
			t.Fatalf("no usage windows after the turn; saw %v", windows)
		}
	}
	require.Contains(t, windows, "antigravity_weekly")
	require.Contains(t, windows, "antigravity_5_hour")
}
