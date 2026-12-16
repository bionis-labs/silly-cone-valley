package runtimecheck_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/internal/fakeclock"
	"github.com/bionis-labs/silly-cone-valley/usecases/runtimecheck"
)

var (
	usable    = domain.RuntimeProbe{VersionOutput: "2.1.332 (Claude Code)", SignIn: domain.SignedIn}
	missing   = domain.RuntimeProbe{Missing: true}
	signedOut = domain.RuntimeProbe{VersionOutput: "2.1.332 (Claude Code)", SignIn: domain.SignedOut}
)

type inspector struct {
	mu      sync.Mutex
	probe   domain.RuntimeProbe
	calls   atomic.Int32
	gate    chan struct{}
	slow    time.Duration
	inside  atomic.Int32
	overlap atomic.Bool
}

func (i *inspector) set(p domain.RuntimeProbe) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.probe = p
}

func (i *inspector) Inspect(context.Context) domain.RuntimeProbe {
	if i.inside.Add(1) > 1 {
		i.overlap.Store(true)
	}
	defer i.inside.Add(-1)
	i.calls.Add(1)
	time.Sleep(i.slow)
	if i.gate != nil {
		<-i.gate
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.probe
}

func newService(t *testing.T, first domain.RuntimeProbe) (*runtimecheck.Service, *inspector, *fakeclock.Clock) {
	t.Helper()
	probe := &inspector{probe: first}
	clock := fakeclock.New(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	svc := runtimecheck.New(probe, clock).WithLookAgainEvery(time.Minute)
	t.Cleanup(svc.Close)
	return svc, probe, clock
}

func TestRefusal_BeforeTheFirstCheckNothingMayStart(t *testing.T) {
	svc, probe, _ := newService(t, usable)

	require.Equal(t, "the Claude Code check has not run yet", svc.Refusal())
	require.False(t, svc.Latest().Checked())
	require.Zero(t, probe.calls.Load())
}

func TestCheck_AUsableCLIRefusesNothingAndABlockedOneSaysWhy(t *testing.T) {
	for name, c := range map[string]struct {
		probe domain.RuntimeProbe
		state domain.RuntimeState
		why   string
	}{
		"usable":     {usable, domain.RuntimeOK, ""},
		"newer":      {domain.RuntimeProbe{VersionOutput: "2.2.0", SignIn: domain.SignedIn}, domain.RuntimeNewerMinor, ""},
		"missing":    {missing, domain.RuntimeMissing, "Claude Code was not found"},
		"too old":    {domain.RuntimeProbe{VersionOutput: "2.1.331"}, domain.RuntimeTooOld, "Claude Code 2.1.331 is older than 2.1.332"},
		"unreadable": {domain.RuntimeProbe{VersionOutput: "nope"}, domain.RuntimeUnknownVersion, "Claude Code printed a version this app cannot read (nope)"},
		"signed out": {signedOut, domain.RuntimeNotSignedIn, "Claude Code is not signed in"},
	} {
		svc, _, _ := newService(t, c.probe)

		got := svc.Check(t.Context())

		require.Equal(t, c.state, got.State(), name)
		require.Equal(t, got, svc.Latest(), name)
		require.Equal(t, c.why, svc.Refusal(), name)
	}
}

func TestCheck_AskingAgainFollowsTheCLIAsItChanges(t *testing.T) {
	svc, probe, _ := newService(t, missing)
	require.Equal(t, domain.RuntimeMissing, svc.Check(t.Context()).State())

	probe.set(usable)
	require.Equal(t, domain.RuntimeOK, svc.Check(t.Context()).State())
	require.Empty(t, svc.Refusal())

	probe.set(signedOut)
	require.Equal(t, domain.RuntimeNotSignedIn, svc.Check(t.Context()).State())
	require.NotEmpty(t, svc.Refusal())
}

func TestWhenUsable_FiresOnlyWhenABlockedCLIBecomesUsable(t *testing.T) {
	svc, probe, _ := newService(t, usable)
	var fired atomic.Int32
	svc.WhenUsable(func(_, _ domain.RuntimeCheck) { fired.Add(1) })

	svc.Check(t.Context())
	require.Zero(t, fired.Load(), "the first check is no change")

	svc.Check(t.Context())
	require.Zero(t, fired.Load(), "usable to usable is no change")

	probe.set(missing)
	svc.Check(t.Context())
	require.Zero(t, fired.Load(), "usable to blocked is not an opening")

	svc.Check(t.Context())
	require.Zero(t, fired.Load(), "blocked to blocked is not an opening")

	probe.set(signedOut)
	svc.Check(t.Context())
	require.Zero(t, fired.Load(), "blocked for another reason is not an opening")

	probe.set(usable)
	svc.Check(t.Context())
	require.Equal(t, int32(1), fired.Load())

	svc.Check(t.Context())
	require.Equal(t, int32(1), fired.Load())
}

func TestWhenUsable_ABlockedFirstCheckThatLaterPassesStillOpens(t *testing.T) {
	svc, probe, _ := newService(t, missing)
	var fired atomic.Int32
	svc.WhenUsable(func(_, _ domain.RuntimeCheck) { fired.Add(1) })
	svc.Check(t.Context())

	probe.set(usable)
	svc.Check(t.Context())

	require.Equal(t, int32(1), fired.Load())
}

func TestWhenUsable_ANewerMinorCountsAsUsable(t *testing.T) {
	svc, probe, _ := newService(t, missing)
	var fired atomic.Int32
	svc.WhenUsable(func(_, _ domain.RuntimeCheck) { fired.Add(1) })
	svc.Check(t.Context())

	probe.set(domain.RuntimeProbe{VersionOutput: "3.0.0", SignIn: domain.SignedIn})
	svc.Check(t.Context())

	require.Equal(t, int32(1), fired.Load())
}

func TestSuspect_LooksAgainInTheBackgroundAndManyCallsMakeOneLook(t *testing.T) {
	svc, probe, _ := newService(t, usable)
	svc.Check(t.Context())
	probe.set(missing)
	probe.gate = make(chan struct{})
	before := probe.calls.Load()

	for range 20 {
		svc.Suspect()
	}
	eventually.Until(t, func() bool { return probe.calls.Load() == before+1 }, 5*time.Second, time.Millisecond)
	close(probe.gate)

	eventually.Until(t, func() bool { return svc.Latest().State() == domain.RuntimeMissing }, 5*time.Second, time.Millisecond)
	require.Equal(t, before+1, probe.calls.Load())
}

func TestSuspect_CanLookAgainAfterTheLastLookEnded(t *testing.T) {
	svc, probe, _ := newService(t, usable)
	svc.Check(t.Context())

	probe.set(missing)
	svc.Suspect()
	eventually.Until(t, func() bool { return svc.Latest().State() == domain.RuntimeMissing }, 5*time.Second, time.Millisecond)

	probe.set(usable)
	eventually.Until(t, func() bool {
		svc.Suspect()
		return svc.Latest().State() == domain.RuntimeOK
	}, 5*time.Second, time.Millisecond)
}

func TestCheck_TwoChecksAtOnceNeverProbeAtOnce(t *testing.T) {
	svc, probe, _ := newService(t, usable)
	probe.slow = 5 * time.Millisecond
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { svc.Check(t.Context()) })
	}
	wg.Wait()

	require.False(t, probe.overlap.Load())
	require.Equal(t, int32(8), probe.calls.Load())
}

func TestWatch_LooksAgainEveryIntervalWhileBlockedAndStopsWhenUsable(t *testing.T) {
	svc, probe, clock := newService(t, missing)
	var opened atomic.Int32
	svc.WhenUsable(func(_, _ domain.RuntimeCheck) { opened.Add(1) })
	svc.Check(t.Context())
	svc.Watch()

	armed := func(n int) {
		eventually.Until(t, func() bool { return clock.Calls() >= n }, 5*time.Second, time.Millisecond)
	}
	armed(1)
	clock.Advance(time.Minute)
	eventually.Until(t, func() bool { return probe.calls.Load() == 2 }, 5*time.Second, time.Millisecond)
	require.Equal(t, domain.RuntimeMissing, svc.Latest().State())
	armed(2)

	probe.set(usable)
	clock.Advance(time.Minute)
	eventually.Until(t, func() bool { return svc.Latest().State() == domain.RuntimeOK }, 5*time.Second, time.Millisecond)
	eventually.Until(t, func() bool { return opened.Load() == 1 }, 5*time.Second, time.Millisecond)
	armed(3)

	probed := probe.calls.Load()
	clock.Advance(time.Minute)
	armed(4)
	require.Equal(t, probed, probe.calls.Load(), "a usable CLI is not probed again by the watch")
}

func TestClose_StopsTheWatchAndRefusesFurtherSuspicion(t *testing.T) {
	svc, probe, _ := newService(t, usable)
	svc.Check(t.Context())
	svc.Watch()

	svc.Close()
	calls := probe.calls.Load()
	svc.Suspect()

	eventually.Never(t, func() bool { return probe.calls.Load() != calls }, 300*time.Millisecond, 10*time.Millisecond, "a closed service looks at nothing")
}

func TestWhenUsable_IsToldWhatTheCheckWasAndWhatItIsNow(t *testing.T) {
	svc, probe, _ := newService(t, signedOut)
	var was, now domain.RuntimeCheck
	svc.WhenUsable(func(before, after domain.RuntimeCheck) { was, now = before, after })
	svc.Check(t.Context())

	probe.set(usable)
	svc.Check(t.Context())

	require.Equal(t, domain.RuntimeNotSignedIn, was.State())
	require.Equal(t, domain.RuntimeOK, now.State())
	require.True(t, now.SignedIn(), "a positive login, seen")
	require.False(t, was.SignedIn())

	probe.set(domain.RuntimeProbe{VersionOutput: "2.1.332"})
	svc.Check(t.Context())
	require.False(t, svc.Latest().SignedIn(), "a login nobody saw is not a positive one")
}

func TestClose_IsSafeAgainstSuspectAndWatchRacingIt(t *testing.T) {
	for range 200 {
		svc, _, _ := newService(t, usable)
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(svc.Suspect)
			wg.Go(svc.Watch)
		}
		svc.Close()
		wg.Wait()
		svc.Close()
	}
}
