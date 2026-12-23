package cliupdate_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/cliupdate"
)

var start = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

type installed struct {
	mu      sync.Mutex
	kind    domain.RuntimeKind
	missing bool
	onDisk  string
	known   domain.RuntimeCheck
}

func newInstalled(kind domain.RuntimeKind, version string) *installed {
	i := &installed{kind: kind, onDisk: version, missing: version == ""}
	i.Check(context.Background())
	return i
}

func (i *installed) Latest() domain.RuntimeCheck {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.known
}

func (i *installed) Check(context.Context) domain.RuntimeCheck {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.known = domain.JudgeRuntime(domain.RuntimeProbe{Kind: i.kind, Binary: "/bin/" + string(i.kind), Missing: i.missing, VersionOutput: i.onDisk, SignIn: domain.SignedIn})
	return i.known
}

func (i *installed) release(version string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.onDisk = version
}

type updater struct {
	mu   sync.Mutex
	ran  []string
	does func(ctx context.Context, binary string) error
}

func (u *updater) Update(ctx context.Context, binary string) error {
	u.mu.Lock()
	u.ran = append(u.ran, binary)
	u.mu.Unlock()
	if u.does == nil {
		return nil
	}
	return u.does(ctx, binary)
}

func (u *updater) runs() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string(nil), u.ran...)
}

type quiet struct {
	busy  atomic.Bool
	fails atomic.Bool
	asked atomic.Int32
}

func (q *quiet) WhileQuiet(_ context.Context, _ domain.RuntimeKind, do func()) (bool, error) {
	q.asked.Add(1)
	if q.fails.Load() {
		return false, errors.New("the roster could not be read")
	}
	if q.busy.Load() {
		return false, nil
	}
	do()
	return true, nil
}

type rig struct {
	clock              *fakeclock.Clock
	updater            *updater
	quiet              *quiet
	off                atomic.Bool
	claude, codex, agy *installed
	service            *cliupdate.Service
}

func newRig(t *testing.T) *rig {
	r := &rig{
		clock: fakeclock.New(start), updater: &updater{}, quiet: &quiet{},
		claude: newInstalled(domain.RuntimeClaude, "2.1.357"),
		codex:  newInstalled(domain.RuntimeCodex, "0.180.0"),
		agy:    newInstalled(domain.RuntimeAntigravity, "1.6.3"),
	}
	r.build(t)
	return r
}

func (r *rig) build(t *testing.T) {
	r.service = cliupdate.New([]cliupdate.CLI{
		{Kind: domain.RuntimeClaude, Runtime: r.claude, SafeWhileRunning: true},
		{Kind: domain.RuntimeCodex, Runtime: r.codex},
		{Kind: domain.RuntimeAntigravity, Runtime: r.agy},
	}, r.updater, r.quiet, r.clock).WithSwitch(func() bool { return !r.off.Load() })
	t.Cleanup(r.service.Close)
}

func (r *rig) begin(t *testing.T) {
	t.Helper()
	r.service.Start()
	eventually.Until(t, func() bool { return r.clock.Calls() == 1 }, time.Minute, time.Millisecond, "the loop waits on the clock")
}

const (
	claudeBin = "/bin/claude"
	codexBin  = "/bin/codex"
	agyBin    = "/bin/antigravity"
)

func (r *rig) wait(t *testing.T, minutes int) {
	t.Helper()
	for range minutes {
		seen := r.clock.Calls()
		r.clock.Advance(cliupdate.Tick)
		eventually.Until(t, func() bool { return r.clock.Calls() > seen }, time.Minute, time.Millisecond, "the pass ended")
	}
}

func TestService_UpdatesEveryInstalledCLIAMinuteAfterStartAndThenEveryHour(t *testing.T) {
	r := newRig(t)
	r.begin(t)
	require.Empty(t, r.updater.runs())
	require.Zero(t, r.service.Status(domain.RuntimeClaude))

	r.wait(t, 1)
	require.Equal(t, []string{claudeBin, codexBin, agyBin}, r.updater.runs())
	require.Equal(t, cliupdate.Status{At: start.Add(time.Minute)}, r.service.Status(domain.RuntimeCodex))

	r.wait(t, 59)
	require.Len(t, r.updater.runs(), 3, "nothing runs again inside the hour")
	r.wait(t, 1)
	require.Len(t, r.updater.runs(), 6)
	require.Equal(t, start.Add(61*time.Minute), r.service.Status(domain.RuntimeAntigravity).At)
}

func TestService_LooksAtTheVersionAgainAfterAnUpdate(t *testing.T) {
	r := newRig(t)
	r.updater.does = func(_ context.Context, binary string) error {
		if binary == claudeBin {
			r.claude.release("2.1.360")
		}
		return nil
	}
	r.begin(t)
	r.wait(t, 1)

	require.Equal(t, "2.1.360", r.claude.Latest().Found())
}

func TestService_KeepsTheReasonOfAFailedUpdateUntilOneWorksAndStillUpdatesTheOthers(t *testing.T) {
	r := newRig(t)
	var online atomic.Bool
	r.updater.does = func(_ context.Context, binary string) error {
		if binary == claudeBin && !online.Load() {
			return errors.New("could not reach the server")
		}
		return nil
	}
	r.begin(t)
	r.wait(t, 1)
	require.Equal(t, cliupdate.Status{At: start.Add(time.Minute), Failure: "could not reach the server"}, r.service.Status(domain.RuntimeClaude))
	require.Empty(t, r.service.Status(domain.RuntimeCodex).Failure)
	require.Len(t, r.updater.runs(), 3)

	online.Store(true)
	r.wait(t, 60)
	require.Equal(t, cliupdate.Status{At: start.Add(61 * time.Minute)}, r.service.Status(domain.RuntimeClaude))
}

func TestService_SkipsACLIThatIsNotInstalled(t *testing.T) {
	r := newRig(t)
	r.codex = newInstalled(domain.RuntimeCodex, "")
	r.build(t)
	r.begin(t)
	r.wait(t, 1)

	require.Equal(t, []string{claudeBin, agyBin}, r.updater.runs())
	require.Zero(t, r.service.Status(domain.RuntimeCodex))
}

func TestService_WaitsWhileSomeoneUsesACLIThatCannotChangeUnderThemAndTriesAgainAMinuteLater(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  func(*quiet, bool)
	}{
		{"someone is working", func(q *quiet, v bool) { q.busy.Store(v) }},
		{"nobody can tell", func(q *quiet, v bool) { q.fails.Store(v) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.set(r.quiet, true)
			r.begin(t)
			r.wait(t, 5)
			require.Equal(t, []string{claudeBin}, r.updater.runs())
			require.Zero(t, r.service.Status(domain.RuntimeCodex))

			tt.set(r.quiet, false)
			r.wait(t, 1)
			require.Equal(t, []string{claudeBin, codexBin, agyBin}, r.updater.runs())
		})
	}
}

func TestService_DoesNothingWhileTheSwitchIsOffAndStartsWithinAMinuteOfTurningItOn(t *testing.T) {
	r := newRig(t)
	r.off.Store(true)
	r.begin(t)
	r.wait(t, 90)
	require.Empty(t, r.updater.runs())
	require.Zero(t, r.quiet.asked.Load(), "no idle chat is closed while the switch is off")

	r.off.Store(false)
	r.wait(t, 1)
	require.Len(t, r.updater.runs(), 3)
}

func TestService_CloseEndsAnUpdateInProgressAndRunsNoOther(t *testing.T) {
	r := newRig(t)
	entered := make(chan struct{})
	r.updater.does = func(ctx context.Context, _ string) error {
		close(entered)
		<-ctx.Done()
		return ctx.Err()
	}
	r.begin(t)
	r.clock.Advance(cliupdate.Tick)
	<-entered
	r.service.Close()

	require.Equal(t, []string{claudeBin}, r.updater.runs())
	require.Zero(t, r.service.Status(domain.RuntimeClaude), "an update cut by the engine's end is not a failure")
	r.service.Start()
	r.service.Close()
}
