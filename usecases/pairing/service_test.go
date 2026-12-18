package pairing_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	blob     = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="
	keyLine  = "ecdsa-sha2-nistp256 " + blob + " alex-phone"
	hostPort = 52000
	hostCmd  = "/usr/bin/env '/Applications/Silly-Cone Valley.app/Contents/MacOS/scvd' open"
	macUser  = "alex"
	peer     = "192.168.1.20:51000"
)

var phoneNonce = []byte("0123456789abcdef")

func pinOf(kind string, fill byte) string {
	digest := make([]byte, 32)
	for i := range digest {
		digest[i] = fill
	}
	return kind + " SHA256:" + base64.RawStdEncoding.EncodeToString(digest)
}

var pins = []string{pinOf("ssh-ed25519", 1), pinOf("ecdsa-sha2-nistp256", 2)}

type fakeProbe struct {
	pins  []string
	err   error
	calls atomic.Int32
}

func (f *fakeProbe) HostKeys(context.Context) ([]string, error) {
	f.calls.Add(1)
	return f.pins, f.err
}

type fakeListener struct {
	mu      sync.Mutex
	opens   int
	stops   int
	err     error
	handler pairing.Handler
	ended   func(pairing.End)
	ctx     context.Context
}

func (f *fakeListener) Open(ctx context.Context, h pairing.Handler, ended func(pairing.End)) (int, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return 0, nil, f.err
	}
	f.opens++
	f.handler, f.ended, f.ctx = h, ended, ctx
	return 40000 + f.opens, func() { f.mu.Lock(); f.stops++; f.mu.Unlock() }, nil
}

func (f *fakeListener) stopped() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stops
}

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	at      time.Time
	f       func()
	stopped bool
}

func newClock() *fakeClock { return &fakeClock{now: time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &fakeTimer{at: c.now.Add(d), f: f}
	c.timers = append(c.timers, timer)
	return func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		was := !timer.stopped
		timer.stopped = true
		return was
	}
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	var due []*fakeTimer
	for _, timer := range c.timers {
		if !timer.stopped && !timer.at.After(c.now) {
			timer.stopped = true
			due = append(due, timer)
		}
	}
	c.mu.Unlock()
	for _, timer := range due {
		timer.f()
	}
}

type fakeStore struct {
	mu      sync.Mutex
	lines   []string
	waiting chan struct{}
	release chan struct{}
	err     error
}

func (f *fakeStore) Lines(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lines), f.err
}

func (f *fakeStore) Remove(_ context.Context, drop func(string) bool) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before := len(f.lines)
	f.lines = slices.DeleteFunc(f.lines, drop)
	return before - len(f.lines), f.err
}

func (f *fakeStore) Append(_ context.Context, line, _ string) (bool, error) {
	if f.waiting != nil {
		close(f.waiting)
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	if slices.Contains(f.lines, line) {
		return false, nil
	}
	f.lines = append(f.lines, line)
	return true, nil
}

func (f *fakeStore) written() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lines)
}

type fakeHost struct{}

func (fakeHost) Host() phones.Host { return phones.Host{Port: hostPort, Command: hostCmd} }

type rig struct {
	service  *pairing.Service
	probe    *fakeProbe
	listener *fakeListener
	clock    *fakeClock
	store    *fakeStore
	keys     *phones.Service
	closed   []string
	mu       sync.Mutex
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{probe: &fakeProbe{pins: pins}, listener: &fakeListener{}, clock: newClock(), store: &fakeStore{}}
	r.keys = phones.New(r.store, fakeHost{})
	r.service = pairing.New(pairing.Ports{Probe: r.probe, Listener: r.listener, Clock: r.clock, Random: rand.Reader}, r.keys, macUser)
	r.service.OnClosed(func(session string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.closed = append(r.closed, session)
	})
	return r
}

func (r *rig) closedSessions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.closed)
}

func (r *rig) input() phones.Input { return phones.Input{Port: hostPort, Command: hostCmd} }

func phoneKey(t *testing.T) domain.PhoneKey {
	t.Helper()
	key, err := domain.ParsePhoneKey(keyLine)
	require.NoError(t, err)
	return key
}

func (r *rig) reachOffer(t *testing.T) domain.PairOffer {
	t.Helper()
	_, err := r.service.Start(t.Context())
	require.NoError(t, err)
	offer, err := r.listener.handler.Hello(domain.PairCommit(phoneKey(t), phoneNonce), peer)
	require.NoError(t, err)
	return offer
}

func (r *rig) reachCode(t *testing.T) string {
	t.Helper()
	offer := r.reachOffer(t)
	code, err := r.listener.handler.Reveal(keyLine, phoneNonce)
	require.NoError(t, err)
	require.Equal(t, domain.PairCode(phoneNonce, offer.MacNonce, phoneKey(t), macUser, pins), code)
	return code
}

func (r *rig) reachConfirmed(t *testing.T) (session, code string) {
	t.Helper()
	code = r.reachCode(t)
	r.listener.handler.Confirm(true)
	snap := r.service.Snapshot()
	require.Equal(t, pairing.StatePhoneConfirmed, snap.State)
	return snap.Session, code
}

func conflictReason(t *testing.T, err error) string {
	t.Helper()
	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.Truef(t, ok, "want a conflict, got %v", err)
	return conflict.Reason
}

func receive(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("no result was sent to the phone")
		return ""
	}
}

func TestPairing_AnHonestPairingWalksEveryStateAndWritesOneLine(t *testing.T) {
	r := newRig(t)
	require.Equal(t, pairing.Snapshot{State: pairing.StateOff}, r.service.Snapshot())

	started, err := r.service.Start(t.Context())
	require.NoError(t, err)
	require.Equal(t, pairing.StateListening, started.State)
	require.NotEmpty(t, started.Session)
	require.Equal(t, 40001, started.Port)
	require.Equal(t, r.clock.Now().Add(3*time.Minute), started.Deadline)
	require.Empty(t, started.Code)

	r.clock.advance(20 * time.Second)
	offer, err := r.listener.handler.Hello(domain.PairCommit(phoneKey(t), phoneNonce), peer)
	require.NoError(t, err)
	require.NoError(t, offer.Check())
	require.Equal(t, pins, offer.HostKeys)
	require.Equal(t, macUser, offer.User)
	require.Equal(t, 160, offer.Seconds)
	snap := r.service.Snapshot()
	require.Equal(t, pairing.StateOffered, snap.State)
	require.Equal(t, peer, snap.Peer)
	require.Empty(t, snap.Code)

	code, err := r.listener.handler.Reveal(keyLine, phoneNonce)
	require.NoError(t, err)
	snap = r.service.Snapshot()
	require.Equal(t, pairing.StateCodeReady, snap.State)
	require.Equal(t, code, snap.Code)
	require.Len(t, code, domain.PairCodeDigits)

	r.listener.handler.Confirm(true)
	snap = r.service.Snapshot()
	require.Equal(t, pairing.StatePhoneConfirmed, snap.State)

	line, err := r.service.Line(snap.Session, code, r.input())
	require.NoError(t, err)
	wantLine, err := domain.AuthorizedLine(phoneKey(t), hostPort, hostCmd)
	require.NoError(t, err)
	require.Equal(t, wantLine, line)
	require.Empty(t, r.store.written(), "the card text is built without writing")

	result, err := r.service.Allow(t.Context(), snap.Session, code, r.input())
	require.NoError(t, err)
	require.True(t, result.Added)
	require.Equal(t, []string{wantLine}, r.store.written())
	require.Equal(t, pairing.ResultAdded, receive(t, r.listener.handler.Result()))
	snap = r.service.Snapshot()
	require.Equal(t, pairing.StateDone, snap.State)
	require.Empty(t, snap.Code)
	require.Equal(t, []string{snap.Session}, r.closedSessions())

	r.listener.ended(pairing.EndDone)
	require.Equal(t, 1, r.listener.stopped())
}

func TestStart_IsRefusedWhileAWindowIsOpenAndOpensNothingMore(t *testing.T) {
	r := newRig(t)
	_, err := r.service.Start(t.Context())
	require.NoError(t, err)

	_, err = r.service.Start(t.Context())

	require.Equal(t, pairing.AlreadyOpen, conflictReason(t, err))
	require.Equal(t, 1, r.listener.opens)
	require.EqualValues(t, 1, r.probe.calls.Load())
}

func TestStart_AProbeFailureRefusesWithTheSentenceAndOpensNothing(t *testing.T) {
	r := newRig(t)
	r.probe.err = errors.New("Remote Login is off. Turn it on in System Settings, General, Sharing.")

	_, err := r.service.Start(t.Context())

	require.Equal(t, "Remote Login is off. Turn it on in System Settings, General, Sharing.", conflictReason(t, err))
	require.Zero(t, r.listener.opens)
	require.Equal(t, pairing.StateOff, r.service.Snapshot().State)
}

func TestStart_ABindFailureLeavesNothingOpenAndAFreshStartWorks(t *testing.T) {
	r := newRig(t)
	r.listener.err = &domain.ConflictError{Reason: "Port 22822 is in use, so this Mac cannot listen for a phone."}

	_, err := r.service.Start(t.Context())

	require.Equal(t, "Port 22822 is in use, so this Mac cannot listen for a phone.", conflictReason(t, err))
	require.Equal(t, pairing.StateOff, r.service.Snapshot().State)
	r.listener.err = nil
	_, err = r.service.Start(t.Context())
	require.NoError(t, err)
}

func TestHandler_AnOfferIsMadeOnceAndOnlyAfterAHello(t *testing.T) {
	r := newRig(t)
	_, err := r.service.Start(t.Context())
	require.NoError(t, err)
	_, err = r.listener.handler.Reveal(keyLine, phoneNonce)
	require.Error(t, err, "a reveal with no hello is refused")

	_, err = r.listener.handler.Hello(domain.PairCommit(phoneKey(t), phoneNonce), peer)
	require.NoError(t, err)
	_, err = r.listener.handler.Hello(domain.PairCommit(phoneKey(t), phoneNonce), peer)

	require.Error(t, err, "a second hello gets no second offer")
}

func TestAllow_RefusesWhateverIsNotTheLiveSessionConfirmedWithItsOwnNumber(t *testing.T) {
	r := newRig(t)
	session, code := r.reachConfirmed(t)

	_, err := r.service.Allow(t.Context(), "someone-else", code, r.input())
	require.Equal(t, pairing.ClosedBeforeDeciding, conflictReason(t, err))
	_, err = r.service.Allow(t.Context(), session, "000000", r.input())
	require.NotEmpty(t, conflictReason(t, err))
	_, err = r.service.Line(session, "000000", r.input())
	require.NotEmpty(t, conflictReason(t, err))
	require.Empty(t, r.store.written())
}

func TestAllow_RefusesBeforeThePhoneConfirmed(t *testing.T) {
	r := newRig(t)
	code := r.reachCode(t)
	session := r.service.Snapshot().Session

	_, err := r.service.Allow(t.Context(), session, code, r.input())
	require.NotEmpty(t, conflictReason(t, err))
	_, err = r.service.Line(session, code, r.input())
	require.NotEmpty(t, conflictReason(t, err))
	require.Empty(t, r.store.written())
}

func TestAllow_AfterACancelADeadlineOrANewSessionNothingIsWritten(t *testing.T) {
	endings := map[string]func(*rig){
		"cancel":   func(r *rig) { r.service.Cancel() },
		"deadline": func(r *rig) { r.clock.advance(3 * time.Minute) },
		"new session": func(r *rig) {
			r.service.Cancel()
			_, err := r.service.Start(context.Background())
			require.NoError(t, err)
		},
	}
	for name, end := range endings {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			session, code := r.reachConfirmed(t)

			end(r)

			_, err := r.service.Allow(t.Context(), session, code, r.input())
			require.Equal(t, pairing.ClosedBeforeDeciding, conflictReason(t, err))
			_, err = r.service.Line(session, code, r.input())
			require.Equal(t, pairing.ClosedBeforeDeciding, conflictReason(t, err))
			require.Empty(t, r.store.written())
		})
	}
}

func TestEndings_EachSendsTheOnClosedHookOnceAndTheSentenceTheDesignGives(t *testing.T) {
	cases := []struct {
		name   string
		reach  func(*rig, *testing.T)
		end    func(*rig)
		reason string
		result string
	}{
		{"no phone in three minutes", func(r *rig, t *testing.T) { _, err := r.service.Start(t.Context()); require.NoError(t, err) }, func(r *rig) { r.clock.advance(3 * time.Minute) }, pairing.ReasonNoPhone, pairing.ResultExpired},
		{"deadline after a phone came", func(r *rig, t *testing.T) { r.reachCode(t) }, func(r *rig) { r.clock.advance(3 * time.Minute) }, pairing.ReasonTimedOut, pairing.ResultExpired},
		{"owner cancels", func(r *rig, t *testing.T) { r.reachCode(t) }, func(r *rig) { r.service.Cancel() }, pairing.ReasonCancelled, pairing.ResultDeclined},
		{"phone says no", func(r *rig, t *testing.T) { r.reachCode(t) }, func(r *rig) { r.listener.handler.Confirm(false) }, pairing.ReasonDeclined, pairing.ResultDeclined},
		{"device left", func(r *rig, t *testing.T) { r.reachOffer(t) }, func(r *rig) { r.listener.ended(pairing.EndLeft) }, pairing.ReasonLeft, pairing.ResultFailed},
		{"commit mismatch", func(r *rig, t *testing.T) { r.reachOffer(t) }, func(r *rig) { r.listener.ended(pairing.EndCommit) }, pairing.ReasonCommit, pairing.ResultFailed},
		{"engine shuts down", func(r *rig, t *testing.T) { r.reachCode(t) }, func(r *rig) { r.service.Close() }, pairing.ReasonShutdown, pairing.ResultFailed},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			tt.reach(r, t)
			session := r.service.Snapshot().Session

			tt.end(r)
			tt.end(r)

			snap := r.service.Snapshot()
			require.Equal(t, pairing.StateClosed, snap.State)
			require.Equal(t, tt.reason, snap.Reason)
			require.Empty(t, snap.Code)
			require.Equal(t, []string{session}, r.closedSessions())
			require.Equal(t, tt.result, receive(t, r.listener.handler.Result()))
			require.Equal(t, 1, r.listener.stopped())
			require.Error(t, r.listener.ctx.Err())
		})
	}
}

func TestAllow_ACancelADeadlineAndASecondAllowDuringTheWriteWaitAndTheResultIsReported(t *testing.T) {
	r := newRig(t)
	session, code := r.reachConfirmed(t)
	r.store.waiting, r.store.release = make(chan struct{}), make(chan struct{})

	var allowed atomic.Int32
	var group sync.WaitGroup
	group.Go(func() {
		result, err := r.service.Allow(t.Context(), session, code, r.input())
		require.NoError(t, err)
		require.True(t, result.Added)
		allowed.Add(1)
	})
	<-r.store.waiting
	require.Equal(t, pairing.StateWriting, r.service.Snapshot().State)

	var overlapped atomic.Int32
	var secondErr error
	group.Go(func() { r.service.Cancel(); overlapped.Add(1) })
	group.Go(func() { r.clock.advance(3 * time.Minute); overlapped.Add(1) })
	group.Go(func() {
		_, secondErr = r.service.Allow(t.Context(), session, code, r.input())
		overlapped.Add(1)
	})
	eventually.Never(t, func() bool { return overlapped.Load() > 0 }, 150*time.Millisecond, 10*time.Millisecond, "a cancel, a deadline and a second Allow wait for the write")
	require.Equal(t, pairing.StateWriting, r.service.Snapshot().State)

	close(r.store.release)
	group.Wait()

	require.Equal(t, 3, int(overlapped.Load()))
	require.EqualValues(t, 1, allowed.Load())
	require.Error(t, secondErr)
	snap := r.service.Snapshot()
	require.Equal(t, pairing.StateDone, snap.State)
	require.Len(t, r.store.written(), 1)
	require.Equal(t, pairing.ResultAdded, receive(t, r.listener.handler.Result()))
	require.Equal(t, []string{session}, r.closedSessions())
}

func TestAllow_AKeyAlreadyAuthorizedByPasteAnswersAlreadyAndWritesNothingMore(t *testing.T) {
	r := newRig(t)
	session, code := r.reachConfirmed(t)
	_, err := r.keys.Authorize(t.Context(), phones.Input{PublicKey: keyLine, Port: hostPort, Command: hostCmd})
	require.NoError(t, err)

	result, err := r.service.Allow(t.Context(), session, code, r.input())

	require.NoError(t, err)
	require.False(t, result.Added)
	require.Len(t, r.store.written(), 1)
	require.Equal(t, pairing.ResultAlready, receive(t, r.listener.handler.Result()))
	require.Equal(t, pairing.StateDone, r.service.Snapshot().State)
}

func TestAllow_AFailedWriteClosesThePairingAndTellsThePhoneItFailed(t *testing.T) {
	r := newRig(t)
	session, code := r.reachConfirmed(t)
	r.store.err = errors.New("disk full")

	_, err := r.service.Allow(t.Context(), session, code, r.input())

	require.Error(t, err)
	require.Equal(t, pairing.StateClosed, r.service.Snapshot().State)
	require.Equal(t, pairing.ResultFailed, receive(t, r.listener.handler.Result()))
	require.Equal(t, []string{session}, r.closedSessions())
}

func TestAllow_ThePhoneKeyComesFromTheSessionNeverFromTheRequest(t *testing.T) {
	r := newRig(t)
	session, code := r.reachConfirmed(t)
	in := r.input()
	in.PublicKey = "ecdsa-sha2-nistp256 AAAA other-key"

	_, err := r.service.Allow(t.Context(), session, code, in)

	require.NoError(t, err)
	want, err := domain.AuthorizedLine(phoneKey(t), hostPort, hostCmd)
	require.NoError(t, err)
	require.Equal(t, []string{want}, r.store.written())
}

func TestStart_ANewWindowAfterAnEndingGetsANewSessionAndTheOldOneStaysDead(t *testing.T) {
	r := newRig(t)
	first, err := r.service.Start(t.Context())
	require.NoError(t, err)
	r.service.Cancel()

	second, err := r.service.Start(t.Context())

	require.NoError(t, err)
	require.NotEqual(t, first.Session, second.Session)
	require.Equal(t, pairing.StateListening, second.State)
	require.Equal(t, []string{first.Session}, r.closedSessions())
}
