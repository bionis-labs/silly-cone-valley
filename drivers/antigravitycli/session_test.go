package antigravitycli

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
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

func (c *scripted) Approve(context.Context, run.ToolRequest) (run.Approval, error) {
	return run.Approval{Allow: c.allow}, nil
}

func fakeRuntime(t *testing.T) *Runtime {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	return New(Options{Binary: exe, Env: append(os.Environ(), "SCV_FAKE_AGY=1"), Home: t.TempDir()})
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
	require.Equal(t, "9.9.9", s.Info().Version)

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.IsType(t, run.SessionStarted{}, got[0])
	require.Equal(t, "Bash", controller.seen[0].Tool)
	require.JSONEq(t, `{"command":"ls -la"}`, string(controller.seen[0].Input))
	require.Contains(t, got, run.Message{Role: "assistant", Text: "done allow"})
	require.Contains(t, got, run.ToolCompleted{ToolUseID: "c1", Size: len(`{"exit_code":0,"output":"x"}`)})
	require.Contains(t, got, run.Usage{Input: 40, Output: 7, CacheRead: 60})
	require.Contains(t, got, run.Context{Tokens: 4321})
	last := got[len(got)-1].(run.TurnCompleted)
	require.False(t, last.IsError)
	require.Equal(t, "done allow", last.Result)
	require.Equal(t, "end_turn", last.StopReason)
}

func TestSession_ADeniedCommandIsRefusedAndTheToolCompletesWithAnError(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictDeny}))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.Contains(t, got, run.ToolCompleted{ToolUseID: "c1", IsError: true, Size: len(`{"exit_code":0,"output":"x"}`)})
	require.Contains(t, got, run.Message{Role: "assistant", Text: "done deny"})
}

func TestSession_AnAskedCommandWaitsForTheOwnersApproval(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictLeftToRuntime, allow: true}))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "list the files"))

	require.Contains(t, collect(t, s, turnEnd), run.Message{Role: "assistant", Text: "done allow"})
}

func TestSession_AQuotaErrorOfAPromptIsAUsageLimitAndTheTurnFails(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()

	require.NoError(t, s.Send(t.Context(), "hit the limit"))
	got := collect(t, s, turnEnd)

	var kinds []run.StatusKind
	for _, e := range got {
		if status, ok := e.(run.Status); ok {
			kinds = append(kinds, status.Kind)
		}
	}
	require.Equal(t, []run.StatusKind{run.StatusUsageLimit}, kinds)
	require.True(t, got[len(got)-1].(run.TurnCompleted).IsError)
}

func TestSession_AMessageSentDuringATurnSteersItAndOnlyTheLastAnswerEndsTheTurn(t *testing.T) {
	s, err := fakeRuntime(t).Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	defer func() { _, _ = s.Stop(context.Background(), time.Second) }()
	require.NoError(t, s.Send(t.Context(), "hang"))
	collect(t, s, func(e run.Event) bool { _, ok := e.(run.SessionStarted); return ok })

	require.NoError(t, s.Send(t.Context(), "list the files"))
	got := collect(t, s, turnEnd)

	require.Equal(t, "done allow", got[len(got)-1].(run.TurnCompleted).Result)
	var ended int
	for _, e := range got {
		if _, ok := e.(run.TurnCompleted); ok {
			ended++
		}
	}
	require.Equal(t, 1, ended)
}

func TestSession_AConversationResumesTheSessionItStartedWith(t *testing.T) {
	runtime := fakeRuntime(t)
	first, err := runtime.Start(t.Context(), spec(t, &scripted{verdict: run.VerdictAllow}))
	require.NoError(t, err)
	_, _ = first.Stop(context.Background(), time.Second)
	remembered, ok := runtime.sessions.lookup("conv-1")
	require.True(t, ok)
	require.Equal(t, "agy-session-1", remembered)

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

func TestSession_AModelIsSetAfterTheSessionOpens(t *testing.T) {
	withModel := spec(t, &scripted{verdict: run.VerdictAllow})
	withModel.Model = "gemini-4-carbon-medium"
	s, err := fakeRuntime(t).Start(t.Context(), withModel)
	require.NoError(t, err)
	_, _ = s.Stop(context.Background(), time.Second)
}

func TestRuntime_TheGatewayWithItsTokenAndTheOwnersFoldersBecomeAServerEntryAndFlags(t *testing.T) {
	config := `{"mcpServers":{"scv":{"type":"http","url":"http://127.0.0.1:4242/mcp","headers":{"Authorization":"Bearer ${SCV_MCP_TOKEN}"}}}}`
	servers := gatewayServers(config, []string{"OTHER=1", "SCV_MCP_TOKEN=run-token"})

	require.Equal(t, []map[string]any{{"type": "http", "name": "scv", "url": "http://127.0.0.1:4242/mcp", "headers": []map[string]string{{"name": "Authorization", "value": "Bearer run-token"}}}}, servers)
	require.Empty(t, gatewayServers("", nil))
	require.Empty(t, gatewayServers(`{"mcpServers":{}}`, nil))

	r := New(Options{Home: "/engine/antigravity"})
	require.Equal(t, []string{"acp", "--stdio", "--gemini-dir", "/engine/antigravity", "--add-dir", "/a b", "--add-dir", "/c"}, r.args(run.SessionSpec{AddDirs: []string{"/a b", "/c"}}))
	require.Equal(t, []string{"acp", "--stdio"}, r.args(run.SessionSpec{OwnSetup: true}))
}

func TestRuntime_ModelsAreReadFromANewSession(t *testing.T) {
	r := fakeRuntime(t)
	r.probeDir = t.TempDir()

	models, err := r.Models(t.Context())

	require.NoError(t, err)
	require.Equal(t, []run.ModelInfo{{ID: "gemini-4-neon-high", Name: "Gemini 4 Neon (High)", Default: true}, {ID: "gemini-4-carbon-medium", Name: "Gemini 4 Carbon (Medium)"}}, models)
}

func TestInspect_AMissingProgramIsReportedAsMissing(t *testing.T) {
	probe := New(Options{Binary: filepath.Join(t.TempDir(), "no-agy")}).Inspect(t.Context())

	require.True(t, probe.Missing)
	require.Equal(t, domain.RuntimeAntigravity, probe.Kind)
}

func TestFailureStatus_AQuotaIsAUsageLimitASignInProblemIsAnAuthFailureAndOtherTextIsNeither(t *testing.T) {
	require.Equal(t, run.StatusUsageLimit, failureStatus("RESOURCE_EXHAUSTED: quota")[0].(run.Status).Kind)
	require.Equal(t, run.StatusAuthFailed, failureStatus("You are not signed in")[0].(run.Status).Kind)
	require.Empty(t, failureStatus("The model is overloaded."))
}
