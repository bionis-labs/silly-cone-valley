package codexcli

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type scripted struct {
	verdict run.Verdict
	allow   bool
	seen    []run.ToolRequest
}

func (c *scripted) Decide(_ context.Context, req run.ToolRequest) (run.Decision, error) {
	c.seen = append(c.seen, req)
	return run.Decision{Verdict: c.verdict}, nil
}

func (c *scripted) Approve(_ context.Context, req run.ToolRequest) (run.Approval, error) {
	return run.Approval{Allow: c.allow}, nil
}

func fakeRuntime(t *testing.T) *Runtime {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	home := t.TempDir()
	return New(Options{Binary: exe, Env: append(os.Environ(), "SCV_FAKE_CODEX=1"), Home: home})
}

func spec(t *testing.T, controller run.Controller) run.SessionSpec {
	t.Helper()
	return run.SessionSpec{ID: "run-1", Session: "conv-1", Dir: t.TempDir(), Regular: true, Controller: controller}
}

func collect(t *testing.T, s run.Session, until func(run.Event) bool) []run.Event {
	t.Helper()
	var got []run.Event
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e, ok := <-s.Events():
			if !ok {
				return got
			}
			got = append(got, e)
			if until(e) {
				return got
			}
		case <-deadline:
			t.Fatalf("no end of turn; saw %#v", got)
		}
	}
}

func turnEnd(e run.Event) bool {
	_, ok := e.(run.TurnCompleted)
	return ok
}

func TestSession_ATurnAsksTheControllerAboutACommandAndReportsTheTurnTheWayTheEngineReadsIt(t *testing.T) {
	controller := &scripted{verdict: run.VerdictAllow}
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, controller))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.IsType(t, run.SessionStarted{}, got[0])
	require.Equal(t, "Bash", controller.seen[0].Tool)
	require.JSONEq(t, `{"command":"ls -la"}`, string(controller.seen[0].Input))
	require.Contains(t, got, run.Message{Role: "assistant", Text: "done accept"})
	require.Contains(t, got, run.ToolCompleted{ToolUseID: "c1"})
	require.Contains(t, got, run.Usage{Input: 40, Output: 7, CacheRead: 60})
	require.Contains(t, got, run.Context{Tokens: 100})
	last := got[len(got)-1].(run.TurnCompleted)
	require.False(t, last.IsError)
	require.Equal(t, "done accept", last.Result)
	var window run.Status
	for _, e := range got {
		if status, ok := e.(run.Status); ok {
			window = status
		}
	}
	require.Equal(t, run.StatusWindow, window.Kind)
	require.InDelta(t, 0.12, window.Utilization, 0.0001)
}

func TestSession_ADeniedCommandIsDeclinedAndTheToolCompletesWithAnError(t *testing.T) {
	controller := &scripted{verdict: run.VerdictDeny}
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, controller))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.Contains(t, got, run.ToolCompleted{ToolUseID: "c1", IsError: true})
	require.Contains(t, got, run.Message{Role: "assistant", Text: "done decline"})
}

func TestSession_AnEngineToolThatWasAskedAboutCompletesWithTheIdOfItsRequestAndTheNextOneWithItsOwn(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "hand in"))
	got := collect(t, s, turnEnd)

	require.Contains(t, got, run.ToolCompleted{ToolUseID: "901"})
	require.Contains(t, got, run.ToolCompleted{ToolUseID: "t2"})
	require.NotContains(t, got, run.ToolCompleted{ToolUseID: "t1"})
}

func TestSession_AnAskedCommandWaitsForTheOwnersApproval(t *testing.T) {
	controller := &scripted{verdict: run.VerdictLeftToRuntime, allow: true}
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, controller))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.Contains(t, got, run.Message{Role: "assistant", Text: "done accept"})
}

func TestSession_AConversationResumesTheThreadItStartedWith(t *testing.T) {
	runtime := fakeRuntime(t)
	first, err := runtime.Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	_, _ = first.Stop(context.Background(), time.Second)
	remembered, ok := runtime.threads.lookup("conv-1")
	require.True(t, ok)
	require.Equal(t, "thread-", remembered)

	resumed := spec(t, &scripted{verdict: run.VerdictAllow})
	resumed.Resume = true
	second, err := runtime.Start(t.Context(), resumed)
	require.NoError(t, err)
	_, _ = second.Stop(context.Background(), time.Second)

	unknown := spec(t, &scripted{verdict: run.VerdictAllow})
	unknown.Session, unknown.Resume = "never-started", true
	_, err = runtime.Start(t.Context(), unknown)
	require.ErrorIs(t, err, run.ErrStartFailed)
}

func TestSession_InterruptingARunningTurnCancelsItAndStopEndsTheProcess(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	require.NoError(t, s.Send(t.Context(), "hang"))
	collect(t, s, func(e run.Event) bool { _, ok := e.(run.SessionStarted); return ok })

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.True(t, result.Cancelled)
	require.False(t, result.Escalated)
	info, err := s.Stop(t.Context(), 5*time.Second)
	require.NoError(t, err)
	require.Zero(t, info.Code)
}

func TestRuntime_TheGatewayAndTheOwnersFoldersBecomeProcessFlags(t *testing.T) {
	config := `{"mcpServers":{"scv":{"type":"http","url":"http://127.0.0.1:4242/mcp","headers":{"Authorization":"Bearer ${SCV_MCP_TOKEN}"}}}}`

	args := sessionArgs(run.SessionSpec{MCPConfig: config, AddDirs: []string{"/a b", "/c"}})

	require.Equal(t, []string{
		"app-server",
		"-c", `mcp_servers.scv.url="http://127.0.0.1:4242/mcp"`,
		"-c", `mcp_servers.scv.bearer_token_env_var="SCV_MCP_TOKEN"`,
		"-c", `sandbox_workspace_write.writable_roots=["/a b","/c"]`,
	}, args)
}
