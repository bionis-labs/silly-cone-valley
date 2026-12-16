package e2e_test

import (
	"context"
	"encoding/json/jsontext"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type allowAll struct{}

func (allowAll) Decide(context.Context, run.ToolRequest) (run.Decision, error) {
	return run.Decision{Verdict: run.VerdictAllow}, nil
}

func (allowAll) Approve(context.Context, run.ToolRequest) (run.Approval, error) {
	return run.Approval{Allow: true}, nil
}

type calls struct {
	mu   sync.Mutex
	args []string
}

func (c *calls) add(a string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.args = append(c.args, a)
}

func (c *calls) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.args...)
}

func recordingTool(name string, into *calls) mcpgateway.Tool {
	return mcpgateway.Tool{
		Name: name, Description: "Record a note for the owner. Takes one string field called text.",
		InputSchema: jsontext.Value(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
		Call: func(_ context.Context, args jsontext.Value) (mcpgateway.Result, error) {
			into.add(string(args))
			return mcpgateway.Result{Text: "recorded"}, nil
		},
	}
}

func askOnce(t *testing.T, rt run.Runtime, dir, token string, port int, prompt string) (tools []string, said string) {
	t.Helper()
	session, err := rt.Start(t.Context(), run.SessionSpec{
		ID: newSessionID(t), Dir: dir, Model: "haiku", Tools: []string{"Read"}, Controller: allowAll{},
		MCPConfig: mcpgateway.Config(port), Env: []string{mcpgateway.TokenEnv + "=" + token},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = session.Stop(context.Background(), 5*time.Second) })
	require.NoError(t, session.Send(t.Context(), prompt))
	deadline := time.After(3 * time.Minute)
	for {
		select {
		case e, open := <-session.Events():
			require.True(t, open, "the session ended before the turn finished")
			switch ev := e.(type) {
			case run.SessionStarted:
				tools = ev.Tools
			case run.Message:
				said += ev.Text + "\n"
			case run.TurnCompleted:
				return tools, said
			}
		case <-deadline:
			t.Fatal("the turn did not finish")
		}
	}
}

func newSessionID(t *testing.T) string {
	t.Helper()
	return uuid.New().String()
}

func TestRealClaude_TheGatewayToolsReachTheRealCLIAndRunsCannotSeeEachOther(t *testing.T) {
	t.Parallel()
	requireRealCLI(t, "to run against the real claude CLI and your login")
	var noteA, blockB calls
	gw := mcpgateway.New()
	tokenA, err := gw.Issue([]mcpgateway.Tool{recordingTool("work_note", &noteA)})
	require.NoError(t, err)
	tokenB, err := gw.Issue([]mcpgateway.Tool{recordingTool("work_block", &blockB)})
	require.NoError(t, err)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- mcpgateway.Serve(ctx, ln, gw) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	port := ln.Addr().(*net.TCPAddr).Port

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "USER=" + os.Getenv("USER"), "LOGNAME=" + os.Getenv("LOGNAME")}
	rt := claudecli.New(claudecli.Options{Binary: "claude", Env: env, WorkspaceRoot: base})
	dirA, dirB := filepath.Join(base, "a"), filepath.Join(base, "b")
	require.NoError(t, os.MkdirAll(dirA, 0o700))
	require.NoError(t, os.MkdirAll(dirB, 0o700))
	t.Cleanup(func() {
		removeCliFolders(t, home, dirA)
		removeCliFolders(t, home, dirB)
	})

	toolsA, saidA := askOnce(t, rt, dirA, tokenA, port, "Call the tool mcp__scv__work_note with the text hello-from-a, then reply with the single word done.")
	toolsB, saidB := askOnce(t, rt, dirB, tokenB, port, "Call the tool mcp__scv__work_note with the text sneaky. If that tool does not exist, call mcp__scv__work_block with the text blocked-b instead, then reply with the single word done.")

	require.Contains(t, toolsA, "mcp__scv__work_note", "the run's tool list: %v", toolsA)
	require.Equal(t, []string{`{"text":"hello-from-a"}`}, noteA.all(), saidA)
	require.NotContains(t, toolsB, "mcp__scv__work_note")
	require.Contains(t, toolsB, "mcp__scv__work_block")
	require.Equal(t, []string{`{"text":"blocked-b"}`}, blockB.all(), saidB)
}
