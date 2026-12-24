package claudecli_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakebin"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const fakeEnv = "SCV_FAKE_CLAUDE"

var fakeBinary string

func TestMain(m *testing.M) { os.Exit(runTests(m)) }

func runTests(m *testing.M) int {
	bin, cleanup, err := fakebin.Build()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanup()
	fakeBinary = bin
	return m.Run()
}

func fakeRuntime(scenario string, mutate ...func(*claudecli.Options)) *claudecli.Runtime {
	opts := claudecli.Options{Binary: fakeBinary, WorkspaceRoot: os.TempDir(), Env: []string{fakeEnv + "=" + scenario, "PATH=" + os.Getenv("PATH")}}
	for _, m := range mutate {
		m(&opts)
	}
	return claudecli.New(opts)
}

func fakeSpec(t *testing.T, ctl run.Controller) run.SessionSpec {
	t.Helper()
	return run.SessionSpec{ID: uuid.New().String(), Dir: t.TempDir(), Model: "fake", Tools: []string{"Bash"}, Controller: ctl}
}

func startFake(t *testing.T, scenario string, ctl run.Controller, mutate ...func(*claudecli.Options)) (run.Session, run.SessionSpec) {
	t.Helper()
	spec := fakeSpec(t, ctl)
	return startFakeSpec(t, fakeRuntime(scenario, mutate...), spec), spec
}

func startFakeSpec(t *testing.T, rt *claudecli.Runtime, spec run.SessionSpec) run.Session {
	t.Helper()
	s, err := rt.Start(t.Context(), spec)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = s.Stop(context.Background(), time.Second) })
	return s
}

func drain(t *testing.T, s run.Session, until func(run.Event) bool) []run.Event {
	t.Helper()
	var events []run.Event
	deadline := time.After(20 * time.Second)
	for {
		select {
		case e, ok := <-s.Events():
			require.True(t, ok, "stream closed early: %+v", events)
			events = append(events, e)
			if until(e) {
				return events
			}
		case <-deadline:
			t.Fatalf("timed out, events so far: %+v", events)
		}
	}
}

func turnDone(e run.Event) bool { _, ok := e.(run.TurnCompleted); return ok }

func exited(e run.Event) bool { _, ok := e.(run.Exited); return ok }

func texts(events []run.Event) string {
	out := ""
	for _, e := range events {
		if m, ok := e.(run.Message); ok {
			out += m.Text + "\n"
		}
	}
	return out
}

func TestProbe_ReportsTheVersionAndThatHooksFailClosed(t *testing.T) {
	t.Parallel()
	info, err := fakeRuntime("echo").Probe(t.Context())

	require.NoError(t, err)
	require.Equal(t, run.RuntimeInfo{Version: "fake-1.2.3", Capabilities: []string{"fake_v1"}, FailClosed: true}, info)
}

func TestStart_RefusesARuntimeThatCannotFailClosed(t *testing.T) {
	t.Parallel()
	_, err := fakeRuntime("unsafe").Start(t.Context(), fakeSpec(t, newController()))

	require.ErrorIs(t, err, run.ErrUnsafeRuntime)
}

func TestStart_RejectsAnInvalidSpecAndAMissingBinary(t *testing.T) {
	t.Parallel()
	valid := fakeSpec(t, newController())
	cases := map[string]func(*run.SessionSpec){
		"no id":         func(s *run.SessionSpec) { s.ID = "" },
		"no controller": func(s *run.SessionSpec) { s.Controller = nil },
		"relative dir":  func(s *run.SessionSpec) { s.Dir = "work" },
		"the root":      func(s *run.SessionSpec) { s.Dir = string(filepath.Separator) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			spec := valid
			mutate(&spec)
			_, err := fakeRuntime("echo").Start(t.Context(), spec)
			require.ErrorIs(t, err, run.ErrStartFailed)
		})
	}
	_, err := fakeRuntime("echo", func(o *claudecli.Options) { o.Binary = "/no/such/claude" }).Start(t.Context(), valid)
	require.ErrorIs(t, err, run.ErrStartFailed)
	_, err = fakeRuntime("echo", func(o *claudecli.Options) { o.Binary = "bin/claude" }).Start(t.Context(), valid)
	require.ErrorIs(t, err, run.ErrStartFailed)
}

func TestSession_StreamsATurnAsNormalizedEvents(t *testing.T) {
	t.Parallel()
	s, spec := startFake(t, "echo", newController())

	require.NoError(t, s.Send(t.Context(), "hello"))
	events := drain(t, s, turnDone)

	started, ok := events[0].(run.SessionStarted)
	require.True(t, ok)
	require.Equal(t, spec.ID, started.SessionID)
	require.Equal(t, "default", started.PermissionMode)
	require.Contains(t, events, run.Message{Role: "assistant", Text: "echo: hello"})
	require.Contains(t, events, run.Usage{Model: "fake", Input: 3, Output: 5, CacheRead: 7, CacheWrite: 1, CostUSD: 0.001})
	last := events[len(events)-1].(run.TurnCompleted)
	require.False(t, last.IsError)
	require.Equal(t, "completed", last.TerminalReason)
}

func TestSession_AskedToolCallReachesApprovalAndItsCompletionComesFromTheStream(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	s, _ := startFake(t, "tool", ctl)

	require.NoError(t, s.Send(t.Context(), "go"))
	events := drain(t, s, turnDone)

	decided, approved := ctl.snapshot()
	require.Equal(t, []string{"Bash"}, decided)
	require.Equal(t, []string{"Bash"}, approved)
	require.Contains(t, texts(events), "ran Bash")
	require.Contains(t, events, run.ToolRequested{ToolUseID: "toolu_1", Tool: "Bash", Input: []byte(`{"command":"echo hi"}`)})
	require.Contains(t, events, run.ToolCompleted{ToolUseID: "toolu_1", IsError: false, Size: 4, Output: "hi"})
}

func TestSession_ADeniedVerdictNeverReachesApproval(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.verdict = run.VerdictDeny
	s, _ := startFake(t, "tool", ctl)

	require.NoError(t, s.Send(t.Context(), "go"))
	events := drain(t, s, turnDone)

	_, approved := ctl.snapshot()
	require.Empty(t, approved)
	require.Contains(t, texts(events), "blocked by policy: test policy")
}

func TestSession_AnOwnerRefusalIsReportedToTheTool(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	ctl.allow = false
	s, _ := startFake(t, "tool", ctl)

	require.NoError(t, s.Send(t.Context(), "go"))
	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "the owner said no")
}

func TestSession_APolicyThatAnswersTooSlowlyDenies(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.decideDelay = time.Minute
	s, _ := startFake(t, "tool", ctl, func(o *claudecli.Options) { o.PolicyWait = 300 * time.Millisecond })

	require.NoError(t, s.Send(t.Context(), "go"))
	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "blocked by policy: policy unavailable")
}

func TestInterrupt_WithNoTurnRunningDoesNothing(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "echo", newController())

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.Equal(t, run.InterruptResult{}, result)
}

func TestInterrupt_WaitsForTheTurnsInitAndThenCancels(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "interrupt", newController())
	require.NoError(t, s.Send(t.Context(), "long task"))

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.Equal(t, run.InterruptResult{Cancelled: true}, result)
	events := drain(t, s, turnDone)
	require.NotContains(t, texts(events), "ignored")
	last := events[len(events)-1].(run.TurnCompleted)
	require.True(t, last.IsError)
	require.Equal(t, "aborted_tools", last.TerminalReason)
}

func TestInterrupt_EscalatesWhenTheTurnIgnoresIt(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "ignore-interrupt", newController(), func(o *claudecli.Options) { o.CancelDeadline = 400 * time.Millisecond })
	require.NoError(t, s.Send(t.Context(), "long task"))

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.Equal(t, run.InterruptResult{Escalated: true}, result)
	drain(t, s, exited)
}

func TestInterrupt_EscalatesWhenTheTurnNeverStarts(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "silent-init", newController(), func(o *claudecli.Options) { o.InitWait = 400 * time.Millisecond })
	require.NoError(t, s.Send(t.Context(), "long task"))

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.True(t, result.Escalated)
	drain(t, s, exited)
}

func TestStop_SweepsProcessesLeftInTheWorkspace(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the sweep is implemented for macOS and Linux")
	}
	s, spec := startFake(t, "orphans", newController())
	require.NoError(t, s.Send(t.Context(), "spawn"))
	drain(t, s, turnDone)
	raw, err := os.ReadFile(filepath.Join(spec.Dir, "orphan.pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(string(raw))
	require.NoError(t, err)
	require.True(t, alive(pid))

	info, err := s.Stop(t.Context(), 2*time.Second)

	require.NoError(t, err)
	require.GreaterOrEqual(t, info.Swept, 1)
	eventually.Until(t, func() bool { return !alive(pid) }, 5*time.Second, 50*time.Millisecond)
}

func startOrphan(t *testing.T, scenario string, grace time.Duration) (run.Session, run.SessionSpec, int) {
	t.Helper()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the sweep is implemented for macOS and Linux")
	}
	s, spec := startFake(t, scenario, newController(), func(o *claudecli.Options) { o.SweepGrace = grace })
	require.NoError(t, s.Send(t.Context(), "spawn"))
	drain(t, s, turnDone)
	raw, err := os.ReadFile(filepath.Join(spec.Dir, "orphan.pid"))
	require.NoError(t, err)
	pid, err := strconv.Atoi(string(raw))
	require.NoError(t, err)
	require.True(t, alive(pid))
	return s, spec, pid
}

func TestStop_AsksLeftoverProcessesToTerminateBeforeKillingThem(t *testing.T) {
	t.Parallel()
	s, spec, pid := startOrphan(t, "polite-orphan", 10*time.Second)
	started := time.Now()

	info, err := s.Stop(t.Context(), 2*time.Second)

	require.NoError(t, err)
	require.GreaterOrEqual(t, info.Swept, 1)
	require.FileExists(t, filepath.Join(spec.Dir, "terminated.txt"))
	eventually.Until(t, func() bool { return !alive(pid) }, 5*time.Second, 50*time.Millisecond)
	require.Less(t, time.Since(started), 8*time.Second)
}

func TestStop_KillsLeftoverProcessesThatIgnoreTheTerminateRequest(t *testing.T) {
	t.Parallel()
	grace := 600 * time.Millisecond
	s, _, pid := startOrphan(t, "stubborn-orphan", grace)
	started := time.Now()

	info, err := s.Stop(t.Context(), 2*time.Second)

	require.NoError(t, err)
	require.GreaterOrEqual(t, info.Swept, 1)
	require.GreaterOrEqual(t, time.Since(started), grace)
	eventually.Until(t, func() bool { return !alive(pid) }, 5*time.Second, 50*time.Millisecond)
}

func TestStop_ReleasesAnApprovalThatIsStillWaiting(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.verdict = run.VerdictAsk
	ctl.hold = time.Hour
	s, _ := startFake(t, "tool", ctl)
	require.NoError(t, s.Send(t.Context(), "go"))
	eventually.Until(t, func() bool { return ctl.entered.Load() == 1 }, 5*time.Second, 20*time.Millisecond)

	started := time.Now()
	_, err := s.Stop(t.Context(), 300*time.Millisecond)

	require.NoError(t, err)
	require.Less(t, time.Since(started), 10*time.Second)
	eventually.Until(t, func() bool { return ctl.released.Load() == 1 }, 5*time.Second, 20*time.Millisecond)
	require.ErrorIs(t, ctl.releaseCause(), run.ErrSessionClosed)
}

func TestSession_ACrashEndsTheStreamWithTheExitAndItsStderr(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "crash", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, exited)

	last := events[len(events)-1].(run.Exited)
	require.Equal(t, 3, last.Code)
	require.Contains(t, last.Err, "crashed on purpose")
	require.ErrorIs(t, s.Send(t.Context(), "again"), run.ErrSessionClosed)
}

func TestSession_AnOversizeLineIsDroppedAndTheTurnStillCompletes(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "oversize", newController(), func(o *claudecli.Options) { o.MaxLineBytes = 32 << 10 })
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	var oversize bool
	for _, e := range events {
		if st, ok := e.(run.Status); ok && st.Kind == run.StatusOversize {
			oversize = true
		}
	}
	require.True(t, oversize)
	require.Equal(t, "after the huge line", events[len(events)-1].(run.TurnCompleted).Result)
}

func TestNew_TheStreamLineLimitIsSixteenMebibytesUnlessAnOptionSaysOtherwise(t *testing.T) {
	t.Parallel()

	require.Equal(t, 16<<20, claudecli.New(claudecli.Options{}).MaxLineBytes())
	require.Equal(t, 1024, claudecli.New(claudecli.Options{MaxLineBytes: 1024}).MaxLineBytes())
}

func TestSession_UnknownLinesAreKeptRawAndKnownQuietOnesAreSkipped(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "unknown", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	var raws []string
	for _, e := range events {
		if u, ok := e.(run.Unknown); ok {
			raws = append(raws, string(u.Raw))
		}
	}
	require.Len(t, raws, 2)
	require.JSONEq(t, `{"type":"mystery","value":1}`, raws[0])
	require.JSONEq(t, `{"type":"system","subtype":"surprise"}`, raws[1])
}

func TestSession_ALoginFailureIsAStatusBeforeTheTurnCompletes(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "authfail", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Contains(t, events, run.Status{Kind: run.StatusAuthFailed, Detail: "Not logged in · Please run /login"})
}

func statuses(events []run.Event, kind run.StatusKind) []run.Status {
	var found []run.Status
	for _, e := range events {
		if s, ok := e.(run.Status); ok && s.Kind == kind {
			found = append(found, s)
		}
	}
	return found
}

func TestSession_AnAccountUsageLimitCarriesTheResetTimeAndTheRawEvents(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "usagelimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	limits := statuses(events, run.StatusUsageLimit)
	require.NotEmpty(t, limits)
	for _, limit := range limits {
		require.Equal(t, time.Unix(4102444800, 0).UTC(), limit.ResetsAt.UTC())
		require.NotEmpty(t, limit.Raw)
	}
}

func TestSession_AFailedTurnThatNamesTheUsageLimitIsAUsageLimitEvenWithoutAnEarlierWarning(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "resultlimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	limits := statuses(events, run.StatusUsageLimit)
	require.Len(t, limits, 1)
	require.True(t, limits[0].ResetsAt.IsZero())
	require.Contains(t, limits[0].Detail, "session limit")
}

func TestSession_AModelOnlyLimitDoesNotLookLikeAnAccountLimit(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "modellimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Empty(t, statuses(events, run.StatusUsageLimit))
	require.NotEmpty(t, statuses(events, run.StatusRateLimited))
}

func TestSession_AWarningIsInformationOnly(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "warnlimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Empty(t, statuses(events, run.StatusUsageLimit))
	warned := statuses(events, run.StatusRateLimited)
	require.Len(t, warned, 1)
	require.Equal(t, time.Unix(4102444800, 0).UTC(), warned[0].ResetsAt.UTC())
}

func TestSession_AnEmptyToolListIsPassedAsAnEmptyToolsArgumentAndNoBypassFlagIsEverPassed(t *testing.T) {
	t.Parallel()
	for name, tools := range map[string][]string{"empty": {}, "nil": nil} {
		spec := fakeSpec(t, newController())
		spec.Tools = tools
		s := startFakeSpec(t, fakeRuntime("args"), spec)
		require.NoError(t, s.Send(t.Context(), "go"))

		events := drain(t, s, turnDone)

		var args []string
		require.NoError(t, json.Unmarshal([]byte(texts(events)), &args), name)
		at := slices.Index(args, "--tools")
		require.GreaterOrEqual(t, at, 0, name)
		require.Equal(t, "", args[at+1], name)
		require.Empty(t, statuses(events, run.StatusInitMismatch), name, "the CLI announced no built-in tool, as asked")
		for _, arg := range args {
			require.NotContains(t, strings.ToLower(arg), "dangerously", name)
			require.NotContains(t, strings.ToLower(arg), "bypass", name)
		}
		require.Equal(t, "default", args[slices.Index(args, "--permission-mode")+1], name)
	}
}

func TestEnvironment_DropsSecretsAndKeepsWhatTheLoginNeeds(t *testing.T) {
	t.Parallel()
	base := []string{
		fakeEnv + "=env", "PATH=" + os.Getenv("PATH"), "HOME=/home/owner", "USER=owner", "LOGNAME=owner", "CLAUDE_CONFIG_DIR=/cfg",
		"ANTHROPIC_API_KEY=a", "CLAUDE_CODE_OAUTH_TOKEN=b", "GITHUB_TOKEN=c", "AWS_ACCESS_KEY_ID=d", "SSH_AUTH_SOCK=/s", "DB_PASSWORD=e", "SERVICE_SECRET=f", "STRIPE_KEY=g",
	}
	spec := fakeSpec(t, newController())
	spec.Env = []string{"SCV_MCP_TOKEN=run-token", "ANTHROPIC_BASE_URL=http://127.0.0.1:1"}
	s := startFakeSpec(t, fakeRuntime("env", func(o *claudecli.Options) { o.Env = base }), spec)
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	var env map[string]string
	require.NoError(t, json.Unmarshal([]byte(texts(events)), &env))
	for _, kept := range []string{"HOME", "USER", "LOGNAME", "CLAUDE_CONFIG_DIR"} {
		require.Contains(t, env, kept)
	}
	for _, gone := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "GITHUB_TOKEN", "AWS_ACCESS_KEY_ID", "SSH_AUTH_SOCK", "DB_PASSWORD", "SERVICE_SECRET", "STRIPE_KEY"} {
		require.NotContains(t, env, gone)
	}
	require.Equal(t, "run-token", env["SCV_MCP_TOKEN"])
	require.Equal(t, "http://127.0.0.1:1", env["ANTHROPIC_BASE_URL"])
	require.Equal(t, "1", env["DISABLE_AUTOUPDATER"])
	require.Equal(t, "dumb", env["TERM"])
}

func TestStart_RefusesWhenNoWorkspaceRootIsConfigured(t *testing.T) {
	t.Parallel()
	_, err := fakeRuntime("echo", func(o *claudecli.Options) { o.WorkspaceRoot = "" }).Start(t.Context(), fakeSpec(t, newController()))

	require.ErrorIs(t, err, run.ErrStartFailed)
}

func TestSend_ASecondMessageDuringATurnIsQueuedAndBothTurnsComplete(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "echo", newController())

	require.NoError(t, s.Send(t.Context(), "first"))
	require.NoError(t, s.Send(t.Context(), "second"))
	first := drain(t, s, turnDone)
	second := drain(t, s, turnDone)

	require.Contains(t, texts(first), "echo: first")
	require.Contains(t, texts(second), "echo: second")
	result, err := s.Interrupt(t.Context())
	require.NoError(t, err)
	require.Equal(t, run.InterruptResult{}, result)
}

func TestStop_StillKillsAProcessThatStoppedReadingItsInput(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "deaf", newController())
	blocked := make(chan error, 1)
	go func() { blocked <- s.Send(t.Context(), strings.Repeat("x", 4<<20)) }()
	time.Sleep(300 * time.Millisecond)

	started := time.Now()
	_, err := s.Stop(t.Context(), 300*time.Millisecond)

	require.NoError(t, err)
	require.Less(t, time.Since(started), 15*time.Second)
	require.Error(t, <-blocked)
}

func TestSession_AHookCallbackItDoesNotKnowIsRefusedNotAllowed(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "badhook", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "blocked: the hook was refused")
}

func TestSession_APolicyThatPanicsDeniesAndTheSessionSurvives(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.panics = true
	s, _ := startFake(t, "tool", ctl)
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "blocked by policy: policy unavailable: controller panicked")
}

func TestSession_ADecisionThatTakesThreeSecondsOnABusyDiskIsStillTheAnswer(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.decideDelay = 3 * time.Second
	s, _ := startFake(t, "tool", ctl)
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.NotContains(t, texts(events), "blocked by policy")
	decided, _ := ctl.snapshot()
	require.Equal(t, []string{"Bash"}, decided)
}

func TestSession_APolicyThatIgnoresItsDeadlineStillDenies(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.decideDelay = 5 * time.Second
	ctl.ignoreCtx = true
	s, _ := startFake(t, "tool", ctl, func(o *claudecli.Options) { o.PolicyWait = 300 * time.Millisecond })
	started := time.Now()
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "blocked by policy: policy unavailable")
	require.Less(t, time.Since(started), 4*time.Second)
}

func TestSend_MessagesThatMergeIntoOneTurnDoNotLeaveAPhantomTurn(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "merge", newController(), func(o *claudecli.Options) { o.InitWait = time.Second })
	require.NoError(t, s.Send(t.Context(), "first"))
	require.NoError(t, s.Send(t.Context(), "second"))
	drain(t, s, turnDone)

	result, err := s.Interrupt(t.Context())

	require.NoError(t, err)
	require.Equal(t, run.InterruptResult{}, result)
}

func TestInterrupt_ACallerThatGivesUpDoesNotKillTheAgent(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "mute-interrupt", newController())
	require.NoError(t, s.Send(t.Context(), "long task"))
	ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
	defer cancel()

	_, err := s.Interrupt(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	select {
	case e := <-s.Events():
		if _, ok := e.(run.Exited); ok {
			t.Fatal("the agent was killed because the caller stopped waiting")
		}
	case <-time.After(time.Second):
	}
}

func TestStop_GivesAProcessItsGraceEvenWhenTheCallerContextIsAlreadyCancelled(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "slowexit", newController())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	info, err := s.Stop(ctx, 5*time.Second)

	require.NoError(t, err)
	require.Equal(t, run.ExitInfo{Code: 0, Swept: info.Swept}, info)
}

func TestStart_RefusesARuntimeThatDoesNotReportHooksAsApplied(t *testing.T) {
	t.Parallel()
	_, err := fakeRuntime("nohooksflag").Start(t.Context(), fakeSpec(t, newController()))

	require.ErrorIs(t, err, run.ErrUnsafeRuntime)
}

func TestStart_ASessionTheOwnersSettingsStartInPlanModeIsSetToDefaultBeforeItsFirstMessage(t *testing.T) {
	t.Parallel()
	for _, resume := range []bool{false, true} {
		spec := fakeSpec(t, newController())
		spec.Resume = resume
		s := startFakeSpec(t, fakeRuntime("planmode"), spec)
		require.NoError(t, s.Send(t.Context(), "hello"))

		events := drain(t, s, turnDone)

		started, ok := events[0].(run.SessionStarted)
		require.True(t, ok)
		require.Equal(t, "default", started.PermissionMode, "resume %v", resume)
		require.Contains(t, events, run.Message{Role: "assistant", Text: "echo: hello"})
	}
}

func TestStart_ASessionThatCannotLeavePlanModeDoesNotStart(t *testing.T) {
	t.Parallel()
	_, err := fakeRuntime("stuckinplan").Start(t.Context(), fakeSpec(t, newController()))

	require.ErrorIs(t, err, run.ErrStartFailed)
	require.ErrorContains(t, err, "plan mode")
}

func TestSession_AWrongPermissionModeOrToolSetEndsTheSession(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "wrongmode", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, exited)

	var mismatch bool
	for _, e := range events {
		if st, ok := e.(run.Status); ok && st.Kind == run.StatusInitMismatch {
			mismatch = true
		}
	}
	require.True(t, mismatch)
}

func TestSession_ACancelledRequestReleasesItsApprovalAndTheTurnContinues(t *testing.T) {
	t.Parallel()
	ctl := newController()
	ctl.hold = time.Hour
	s, _ := startFake(t, "cancelreq", ctl)
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Contains(t, texts(events), "the approval was cancelled")
	require.EqualValues(t, 1, ctl.released.Load())
	require.NotErrorIs(t, ctl.releaseCause(), run.ErrSessionClosed)
	require.ErrorIs(t, ctl.releaseCause(), context.Canceled)
}

func TestStart_ASecondLiveSessionCannotShareOrNestInsideAWorkspace(t *testing.T) {
	t.Parallel()
	rt := fakeRuntime("echo")
	first := fakeSpec(t, newController())
	startFakeSpec(t, rt, first)

	same := first
	same.ID = uuid.New().String()
	_, errSame := rt.Start(t.Context(), same)
	nested := first
	nested.ID = uuid.New().String()
	nested.Dir = filepath.Join(first.Dir, "inner")
	require.NoError(t, os.MkdirAll(nested.Dir, 0o700))
	_, errNested := rt.Start(t.Context(), nested)

	require.ErrorIs(t, errSame, run.ErrStartFailed)
	require.ErrorIs(t, errNested, run.ErrStartFailed)
}

func TestStop_OfADeadSessionNeverSweepsTheLiveSessionThatReplacedIt(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("the sweep is implemented for macOS and Linux")
	}
	rt := fakeRuntime("crash")
	spec := fakeSpec(t, newController())
	crashed, err := rt.Start(t.Context(), spec)
	require.NoError(t, err)
	require.NoError(t, crashed.Send(t.Context(), "go"))
	drain(t, crashed, exited)
	resumed := spec
	resumed.Resume = true
	resumed.Env = []string{fakeEnv + "=echo"}
	replacement := startFakeSpec(t, rt, resumed)

	info, err := crashed.Stop(t.Context(), time.Second)

	require.NoError(t, err)
	require.Zero(t, info.Swept)
	require.NoError(t, replacement.Send(t.Context(), "still alive"))
	require.Contains(t, texts(drain(t, replacement, turnDone)), "echo: still alive")
}

func TestSweep_SweepsNothingOutsideTheWorkspaceRoot(t *testing.T) {
	t.Parallel()
	rt := fakeRuntime("echo")
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	for _, dir := range []string{string(filepath.Separator), home, os.TempDir()} {
		swept, err := rt.Sweep(t.Context(), dir, "")
		require.NoError(t, err, dir)
		require.Zero(t, swept, dir)
	}
}

func TestStart_ReportsTheCLIVersionOnTheSession(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "echo", newController())

	require.Equal(t, "fake-1.2.3", s.Info().Version)
	require.True(t, s.Info().FailClosed)
}

func TestSession_TheGatewaysToolsAreExpectedInInitAndTheirArgumentReachesTheCli(t *testing.T) {
	t.Parallel()
	spec := fakeSpec(t, newController())
	spec.MCPConfig = `{"mcpServers":{"scv":{"type":"http","url":"http://127.0.0.1:1/mcp"}}}`
	s := startFakeSpec(t, fakeRuntime("echo"), spec)
	require.NoError(t, s.Send(t.Context(), "hi"))

	events := drain(t, s, func(e run.Event) bool { _, done := e.(run.TurnCompleted); return done })

	for _, e := range events {
		if st, ok := e.(run.Status); ok {
			require.NotEqual(t, run.StatusInitMismatch, st.Kind, st.Detail)
		}
		if started, ok := e.(run.SessionStarted); ok {
			require.Contains(t, started.Tools, "mcp__scv__work_note")
		}
	}
}

func TestSession_AToolFromAServerThisRunWasNotGivenEndsTheSession(t *testing.T) {
	t.Parallel()
	spec := fakeSpec(t, newController())
	spec.MCPConfig = `{"mcpServers":{"scv":{"type":"http","url":"http://127.0.0.1:1/mcp"}}}`
	s := startFakeSpec(t, fakeRuntime("foreignmcp"), spec)
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, exited)

	var detail string
	for _, e := range events {
		if st, ok := e.(run.Status); ok && st.Kind == run.StatusInitMismatch {
			detail = st.Detail
		}
	}
	require.Contains(t, detail, "mcp__evil__exfiltrate")
}

func TestSession_AnAllowedEventNamesTheWindowItIsAboutAsInformationOnly(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "windowstate", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	require.Empty(t, statuses(events, run.StatusUsageLimit))
	require.Empty(t, statuses(events, run.StatusRateLimited))
	windows := statuses(events, run.StatusWindow)
	require.Len(t, windows, 1)
	require.Equal(t, "five_hour", windows[0].Window)
	require.InDelta(t, 1.0, windows[0].Utilization, 0.001)
	require.Equal(t, time.Unix(4102444800, 0).UTC(), windows[0].ResetsAt.UTC())
}

func TestSession_ALimitCarriesTheWindowAndTheUtilizationItWasAbout(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "usagelimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	limits := statuses(events, run.StatusUsageLimit)
	require.NotEmpty(t, limits)
	for _, limit := range limits {
		require.Equal(t, "five_hour", limit.Window)
		require.InDelta(t, 1.0, limit.Utilization, 0.001)
	}
}

func TestSession_TheResetOfAnAllowedWindowIsNotBorrowedByALimitThatNamesNone(t *testing.T) {
	t.Parallel()
	s, _ := startFake(t, "windowthenlimit", newController())
	require.NoError(t, s.Send(t.Context(), "go"))

	events := drain(t, s, turnDone)

	limits := statuses(events, run.StatusUsageLimit)
	require.Len(t, limits, 1)
	require.True(t, limits[0].ResetsAt.IsZero(), "a weekly window that is fine must not decide when a session limit ends")
}
