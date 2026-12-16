package claudecli_test

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/claudecli"
)

func inspectWith(t *testing.T, state string) domain.RuntimeProbe {
	t.Helper()
	return fakeRuntime("echo", func(o *claudecli.Options) {
		o.Env = append(o.Env, "SCV_FAKE_CLAUDE_CHECK="+state)
	}).Inspect(t.Context())
}

func TestInspect_TheProbeTellsWhatTheCLISaid(t *testing.T) {
	for state, want := range map[string]domain.RuntimeProbe{
		"":              {VersionOutput: "2.1.332 (Claude Code)\n", SignIn: domain.SignedIn},
		"old":           {VersionOutput: "2.1.331 (Claude Code)\n", SignIn: domain.SignedIn},
		"newer":         {VersionOutput: "2.2.0 (Claude Code)\n", SignIn: domain.SignedIn},
		"garbage":       {VersionOutput: "this is not a version\n", SignIn: domain.SignedIn},
		"unsigned":      {VersionOutput: "2.1.332 (Claude Code)\n", SignIn: domain.SignedOut},
		"nostatus":      {VersionOutput: "2.1.332 (Claude Code)\n", SignIn: domain.SignInUnknown},
		"statusgarbage": {VersionOutput: "2.1.332 (Claude Code)\n", SignIn: domain.SignInUnknown},
		"statusempty":   {VersionOutput: "2.1.332 (Claude Code)\n", SignIn: domain.SignInUnknown},
		"versionfails":  {},
	} {
		want.Kind, want.Binary = domain.RuntimeClaude, fakeBinary
		require.Equal(t, want, inspectWith(t, state), "state %q", state)
	}
}

func TestInspect_EveryProbeJudgesToTheStateTheCardNeeds(t *testing.T) {
	for state, want := range map[string]domain.RuntimeState{
		"":              domain.RuntimeOK,
		"old":           domain.RuntimeTooOld,
		"newer":         domain.RuntimeNewerMinor,
		"garbage":       domain.RuntimeUnknownVersion,
		"unsigned":      domain.RuntimeNotSignedIn,
		"nostatus":      domain.RuntimeOK,
		"statusgarbage": domain.RuntimeOK,
		"statusempty":   domain.RuntimeOK,
		"versionfails":  domain.RuntimeUnknownVersion,
	} {
		require.Equal(t, want, domain.JudgeRuntime(inspectWith(t, state)).State(), "state %q", state)
	}
}

func TestInspect_ABinaryThatIsNotThereIsMissingWhetherNamedByPathOrOnThePath(t *testing.T) {
	empty := t.TempDir()
	for name, opts := range map[string]claudecli.Options{
		"absolute path": {Binary: filepath.Join(empty, "claude")},
		"bare name":     {Binary: "scv-no-such-claude", Env: []string{"PATH=" + empty}},
	} {
		got := claudecli.New(opts).Inspect(t.Context())

		require.Equal(t, domain.RuntimeProbe{Kind: domain.RuntimeClaude, Binary: opts.Binary, Missing: true}, got, name)
		require.Equal(t, domain.RuntimeMissing, domain.JudgeRuntime(got).State(), name)
	}
}

func TestInspect_AFileThatIsNotExecutableIsNotMissingAndHasNoReadableVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude")
	require.NoError(t, os.WriteFile(path, []byte("not a program"), 0o600))

	got := claudecli.New(claudecli.Options{Binary: path}).Inspect(t.Context())

	require.Equal(t, domain.RuntimeProbe{Kind: domain.RuntimeClaude, Binary: path}, got)
	require.Equal(t, domain.RuntimeUnknownVersion, domain.JudgeRuntime(got).State())
}

func TestInspect_NoRunStartsAndNoModelIsAsked(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	rt := fakeRuntime("args", func(o *claudecli.Options) { o.Env = append(o.Env, "SCV_FAKE_ARGS_FILE="+argsFile) })

	rt.Inspect(t.Context())

	_, err := os.Stat(argsFile)
	require.ErrorIs(t, err, os.ErrNotExist, "the fake only writes its arguments when it starts a session")
}

func TestInspect_AHungCLIEndsWithinTheOneSharedDeadlineAndNeverBlocksForever(t *testing.T) {
	for state, want := range map[string]domain.RuntimeState{
		"hang":       domain.RuntimeUnknownVersion,
		"statushang": domain.RuntimeOK,
	} {
		rt := fakeRuntime("echo", func(o *claudecli.Options) {
			o.Env = append(o.Env, "SCV_FAKE_CLAUDE_CHECK="+state)
			o.InspectTimeout = 400 * time.Millisecond
		})

		started := time.Now()
		probe := rt.Inspect(t.Context())

		require.Less(t, time.Since(started), 3*time.Second, state)
		require.Equal(t, want, domain.JudgeRuntime(probe).State(), state)
	}
}

func TestInspect_TheTimeoutIsOneBudgetForBothCommandsNotOnePerCommand(t *testing.T) {
	rt := fakeRuntime("echo", func(o *claudecli.Options) {
		o.Env = append(o.Env, "SCV_FAKE_CLAUDE_CHECK=slowhang")
		o.InspectTimeout = time.Second
	})

	started := time.Now()
	rt.Inspect(t.Context())

	require.Less(t, time.Since(started), 1550*time.Millisecond, "the first command takes 600 ms and the hung second one is cut at the same one second deadline, not given its own")
}

func TestInspect_TheDefaultDeadlineLeavesRoomInsideTheShellsStartTimeout(t *testing.T) {
	require.LessOrEqual(t, claudecli.DefaultInspectTimeout, 5*time.Second)
}

type countingHandler struct {
	slog.Handler
	warnings *atomic.Int32
}

func (h countingHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Level == slog.LevelWarn {
		h.warnings.Add(1)
	}
	return nil
}

func (h countingHandler) Enabled(context.Context, slog.Level) bool { return true }

func TestInspect_AProblemThatWentAwayIsLoggedAgainWhenItComesBackAndARepeatIsNot(t *testing.T) {
	var warnings atomic.Int32
	log := slog.New(countingHandler{Handler: slog.DiscardHandler, warnings: &warnings})
	script := filepath.Join(t.TempDir(), "claude")
	write := func(body string) {
		require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n"+body), 0o755))
	}
	rt := claudecli.New(claudecli.Options{Binary: script, Logger: log})

	write("exit 1\n")
	for range 5 {
		rt.Inspect(t.Context())
	}
	require.Equal(t, int32(1), warnings.Load(), "five looks at the same problem, one line")

	write("case \"$1\" in --version) echo 2.1.332;; *) echo '{\"loggedIn\": true}';; esac\n")
	rt.Inspect(t.Context())
	require.Equal(t, int32(1), warnings.Load())

	write("exit 1\n")
	rt.Inspect(t.Context())
	require.Equal(t, int32(2), warnings.Load(), "it came back, so it is news again")
}

func TestInspect_ADifferentProblemIsNewsEvenWhileTheLastOneStands(t *testing.T) {
	var warnings atomic.Int32
	log := slog.New(countingHandler{Handler: slog.DiscardHandler, warnings: &warnings})
	script := filepath.Join(t.TempDir(), "claude")
	write := func(body string) {
		require.NoError(t, os.WriteFile(script, []byte("#!/bin/sh\n"+body), 0o755))
	}
	rt := claudecli.New(claudecli.Options{Binary: script, Logger: log})

	write("exit 1\n")
	rt.Inspect(t.Context())
	write("case \"$1\" in --version) echo 2.1.332;; *) echo nothing;; esac\n")
	rt.Inspect(t.Context())
	rt.Inspect(t.Context())

	require.Equal(t, int32(2), warnings.Load())
}
