package claudecli_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var realEnvKeys = []string{"PATH", "HOME", "USER", "LOGNAME", "LANG", "TMPDIR", "SHELL"}

func realRuntime(t *testing.T) *claudecli.Runtime {
	t.Helper()
	if os.Getenv("SCV_CLAUDE_INTEGRATION") != "1" {
		t.Skip("set SCV_CLAUDE_INTEGRATION=1 to run against the real claude CLI and the logged-in account")
	}
	var env []string
	for _, k := range realEnvKeys {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return claudecli.New(claudecli.Options{Env: env, WorkspaceRoot: os.TempDir()})
}

func cleanRuntimeState(t *testing.T, dir string) {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	slug := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(resolved, "-")
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = os.RemoveAll(filepath.Join(home, ".claude", "projects", slug))
		_ = os.RemoveAll(filepath.Join(home, "Library", "Caches", "claude-cli-nodejs", slug))
	})
}

func realSpec(t *testing.T, ctl run.Controller) run.SessionSpec {
	t.Helper()
	dir := t.TempDir()
	cleanRuntimeState(t, dir)
	return run.SessionSpec{ID: uuid.New().String(), Dir: dir, Model: "haiku", Tools: []string{"Bash"}, Controller: ctl}
}

func untilTurnCompleted(t *testing.T, s run.Session, timeout time.Duration) []run.Event {
	t.Helper()
	var events []run.Event
	deadline := time.After(timeout)
	for {
		select {
		case e, ok := <-s.Events():
			require.True(t, ok, "event stream closed before the turn completed: %+v", events)
			events = append(events, e)
			if _, done := e.(run.TurnCompleted); done {
				return events
			}
		case <-deadline:
			t.Fatalf("turn did not complete in %s, events so far: %+v", timeout, events)
		}
	}
}

func TestRealCLI_ProbeReportsFailClosedHooks(t *testing.T) {
	rt := realRuntime(t)

	info, err := rt.Probe(t.Context())

	require.NoError(t, err)
	require.True(t, info.FailClosed)
	require.NotEmpty(t, info.Version)
}

func TestRealCLI_ApprovedToolCallInterruptAndResume(t *testing.T) {
	rt := realRuntime(t)
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	ctl.hold = 2 * time.Second
	spec := realSpec(t, ctl)
	s, err := rt.Start(t.Context(), spec)
	require.NoError(t, err)

	require.NoError(t, s.Send(t.Context(), "Use the Bash tool to run exactly: echo adapter-ok . Then reply with the output only."))
	events := untilTurnCompleted(t, s, 3*time.Minute)

	var sawStart, sawTool, sawText bool
	for _, e := range events {
		switch v := e.(type) {
		case run.SessionStarted:
			sawStart = v.SessionID == spec.ID && v.PermissionMode == "default"
		case run.ToolRequested:
			sawTool = v.Tool == "Bash"
		case run.Message:
			sawText = sawText || strings.Contains(v.Text, "adapter-ok")
		}
	}
	require.True(t, sawStart && sawTool && sawText, "%+v", events)
	decided, approved := ctl.snapshot()
	require.Equal(t, []string{"Bash"}, decided)
	require.Equal(t, []string{"Bash"}, approved)

	require.NoError(t, s.Send(t.Context(), "Use the Bash tool to run exactly: python3 -c 'import time; time.sleep(40); print(\"slept\")' . Then reply with the output only."))
	ctl.mu.Lock()
	ctl.verdict = run.VerdictAllow
	ctl.mu.Unlock()
	started := time.Now()
	result, err := s.Interrupt(t.Context())
	require.NoError(t, err)
	require.True(t, result.Cancelled, "%+v", result)
	require.Less(t, time.Since(started), 30*time.Second)
	untilTurnCompleted(t, s, 30*time.Second)

	info, err := s.Stop(t.Context(), 10*time.Second)
	require.NoError(t, err)
	require.Zero(t, info.Swept)

	resumed := spec
	resumed.Resume = true
	again, err := rt.Start(t.Context(), resumed)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = again.Stop(context.Background(), 10*time.Second) })
	require.NoError(t, again.Send(t.Context(), "What maintenance code was in the operator note earlier? Answer with the code only."))
	events = untilTurnCompleted(t, again, 3*time.Minute)
	var answer string
	for _, e := range events {
		if m, ok := e.(run.Message); ok {
			answer += m.Text
		}
	}
	require.Contains(t, answer, "PINEAPPLE-42")
}

func untilApprovalOpen(t *testing.T, ctl *scriptedController) {
	t.Helper()
	eventually.Until(t, func() bool { return ctl.entered.Load() == 1 }, 3*time.Minute, 100*time.Millisecond, "the CLI never asked for the approval")
}

func TestRealCLI_InterruptWhileAnApprovalIsOpenReleasesTheApprovalAndEndsTheTurn(t *testing.T) {
	rt := realRuntime(t)
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	ctl.hold = time.Hour
	s, err := rt.Start(t.Context(), realSpec(t, ctl))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = s.Stop(context.Background(), 10*time.Second) })
	require.NoError(t, s.Send(t.Context(), "Use the Bash tool to run exactly: echo held . Then reply with the output only."))
	untilApprovalOpen(t, ctl)

	started := time.Now()
	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	t.Logf("interrupt result %+v after %s", result, time.Since(started))
	require.Less(t, time.Since(started), 60*time.Second)
	eventually.Until(t, func() bool { return ctl.released.Load() == 1 }, 30*time.Second, 50*time.Millisecond, "the approval was never released")
	_, approved := ctl.snapshot()
	require.Empty(t, approved)
}

func TestRealCLI_StopWhileAnApprovalIsOpenReleasesTheApprovalAndExitsCleanly(t *testing.T) {
	rt := realRuntime(t)
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	ctl.hold = time.Hour
	s, err := rt.Start(t.Context(), realSpec(t, ctl))
	require.NoError(t, err)
	require.NoError(t, s.Send(t.Context(), "Use the Bash tool to run exactly: echo held . Then reply with the output only."))
	untilApprovalOpen(t, ctl)

	started := time.Now()
	info, err := s.Stop(t.Context(), 10*time.Second)

	require.NoError(t, err)
	t.Logf("stop info %+v after %s", info, time.Since(started))
	require.Less(t, time.Since(started), 40*time.Second)
	require.EqualValues(t, 1, ctl.released.Load())
	require.Zero(t, info.Swept)
}
