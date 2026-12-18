package connect_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const (
	pinEd25519 = "ssh-ed25519 SHA256:O8Z0tUIsDnYGwoW5D0FkQvJm3Zl3XhlcJ0vWb5Rk7aA"
	pinECDSA   = "ecdsa-sha2-nistp256 SHA256:5mMkFhtI3aE6mEGyYC3c1iL3w2Qc3WjB1l2iY9m0vXs"
	pinStale   = "ssh-rsa SHA256:Zk3a9nF0kYw1g1xH4lWq2l0PzXr0uQ2m5oJ8dN7bT1c"
	pairCode   = "482913"
)

type fakePairer struct {
	mu        sync.Mutex
	hosts     []string
	keys      []domain.PhoneKey
	confirmed []bool
	offer     domain.PairOffer
	code      string
	err       error
	result    string
	resultErr error
	holdOpen  bool
	endWindow context.CancelFunc
	exited    chan struct{}
	entered   chan struct{}
}

func newFakePairer() *fakePairer {
	return &fakePairer{
		offer:   domain.PairOffer{MacNonce: make([]byte, 16), HostKeys: []string{pinEd25519, pinECDSA}, User: "alex", Seconds: 120},
		code:    pairCode,
		result:  "added",
		entered: make(chan struct{}, 4),
	}
}

func (f *fakePairer) Pair(ctx context.Context, host string, key domain.PhoneKey, onCode func(context.Context, string, domain.PairOffer) (bool, error)) (connect.PairReport, error) {
	f.mu.Lock()
	f.hosts = append(f.hosts, host)
	f.keys = append(f.keys, key)
	exited := f.exited
	f.mu.Unlock()
	if exited != nil {
		defer close(exited)
	}
	f.entered <- struct{}{}
	if f.err != nil {
		return connect.PairReport{}, f.err
	}
	if f.holdOpen {
		<-ctx.Done()
		return connect.PairReport{}, ctx.Err()
	}
	window, endWindow := context.WithCancel(ctx)
	defer endWindow()
	f.mu.Lock()
	f.endWindow = endWindow
	f.mu.Unlock()
	match, err := onCode(window, f.code, f.offer)
	report := connect.PairReport{Offer: f.offer}
	if err != nil {
		return report, err
	}
	f.mu.Lock()
	f.confirmed = append(f.confirmed, match)
	f.mu.Unlock()
	if !match {
		return report, nil
	}
	if f.result == "hold" {
		<-ctx.Done()
		return report, ctx.Err()
	}
	report.Result = f.result
	return report, f.resultErr
}

func (f *fakePairer) closeWindow() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.endWindow()
}

func (f *fakePairer) confirmations() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.confirmed...)
}

func (w world) pairHost(t *testing.T) domain.SavedHost { return w.add(t, "Home Mac", "home.example") }

func TestPairBegin_ReturnsTheNumberAndDialsTheSavedHostsName(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)

	code, err := w.svc.PairBegin(t.Context(), home.ID())

	require.NoError(t, err)
	require.Equal(t, pairCode, code)
	require.Equal(t, []string{"home.example"}, w.pairer.hosts)
	require.Equal(t, "scv-phone", w.pairer.keys[0].Comment())
	require.Empty(t, w.pairer.confirmations())
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)
}

func TestPairBegin_AnIPv6HostIsHandedOverBareAndAnUnknownHostIsRefused(t *testing.T) {
	w := newWorld()
	v6, err := w.svc.AddHost(t.Context(), "Lab Mac", "2001:db8::7", 22, "alex")
	require.NoError(t, err)

	_, err = w.svc.PairBegin(t.Context(), v6.ID())
	require.NoError(t, err)
	require.Equal(t, []string{"2001:db8::7"}, w.pairer.hosts)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)

	_, err = w.svc.PairBegin(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPairFinish_SameNumberPinsTheFirstOfferedKeyThenReportsWhatTheMacSaid(t *testing.T) {
	for result, want := range map[string]domain.PairStatus{
		"added":    domain.PairAdded,
		"already":  domain.PairAlready,
		"declined": domain.PairDeclined,
		"failed":   domain.PairFailed,
		"expired":  domain.PairExpired,
	} {
		t.Run(result, func(t *testing.T) {
			w := newWorld()
			home := w.pairHost(t)
			w.pairer.result = result
			_, err := w.svc.PairBegin(t.Context(), home.ID())
			require.NoError(t, err)

			outcome, err := w.svc.PairFinish(t.Context(), true)

			require.NoError(t, err)
			require.Equal(t, domain.PairOutcome{Status: want}, outcome)
			require.Equal(t, []bool{true}, w.pairer.confirmations())
			pinned, ok := w.svc.PinnedKey(t.Context(), home.ID())
			require.True(t, ok)
			require.Equal(t, pinEd25519, pinned)
		})
	}
}

func TestPairFinish_DifferentNumberPinsNothingAndTellsTheMac(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	outcome, err := w.svc.PairFinish(t.Context(), false)

	require.NoError(t, err)
	require.Equal(t, domain.PairOutcome{Status: domain.PairNoMatch}, outcome)
	require.Equal(t, []bool{false}, w.pairer.confirmations())
	_, ok := w.svc.PinnedKey(t.Context(), home.ID())
	require.False(t, ok)
}

func TestPairFinish_ASavedPinThatTheMacOffersIsKeptEvenWhenItIsNotTheFirst(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	require.NoError(t, w.svc.Pin(t.Context(), home.ID(), pinECDSA))
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	outcome, err := w.svc.PairFinish(t.Context(), true)

	require.NoError(t, err)
	require.False(t, outcome.PinReplaced)
	pinned, _ := w.svc.PinnedKey(t.Context(), home.ID())
	require.Equal(t, pinECDSA, pinned)
}

func TestPairFinish_ASavedPinInNoneOfTheOfferedIsReplacedAndTheOutcomeSaysSo(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	require.NoError(t, w.svc.Pin(t.Context(), home.ID(), pinStale))
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	outcome, err := w.svc.PairFinish(t.Context(), true)

	require.NoError(t, err)
	require.Equal(t, domain.PairOutcome{Status: domain.PairAdded, PinReplaced: true}, outcome)
	pinned, _ := w.svc.PinnedKey(t.Context(), home.ID())
	require.Equal(t, pinEd25519, pinned)
}

func TestPairFinish_ASavedPinIsNeverReplacedWhenTheOwnerSaysDifferentNumber(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	require.NoError(t, w.svc.Pin(t.Context(), home.ID(), pinStale))
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	_, err = w.svc.PairFinish(t.Context(), false)

	require.NoError(t, err)
	pinned, _ := w.svc.PinnedKey(t.Context(), home.ID())
	require.Equal(t, pinStale, pinned)
}

func TestPairFinish_WhenTheMacSendsNoResultThePinStaysAndTheOutcomeSaysTheMacDidNotAnswer(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	w.pairer.resultErr = connect.ErrPairNoResult
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	outcome, err := w.svc.PairFinish(t.Context(), true)

	require.NoError(t, err)
	require.Equal(t, domain.PairOutcome{Status: domain.PairNoAnswer}, outcome)
	pinned, _ := w.svc.PinnedKey(t.Context(), home.ID())
	require.Equal(t, pinEd25519, pinned)
}

func TestPairBegin_ADifferentUserOnTheMacStopsBeforeTheNumberWithTheSavedAndTheOfferedName(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	w.pairer.offer.User = "casey"

	code, err := w.svc.PairBegin(t.Context(), home.ID())

	require.EqualError(t, err, "This Mac's user is casey, but you saved it as alex. Fix the saved Mac and pair again.")
	require.Empty(t, code)
	require.Empty(t, w.pairer.confirmations())
	_, ok := w.svc.PinnedKey(t.Context(), home.ID())
	require.False(t, ok)
	w.pairer.offer.User = "alex"
	_, err = w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)
}

func TestPairBegin_EveryFailureOfTheDialIsOneSentenceAndLeavesNoSessionOpen(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"busy":        {connect.ErrPairBusy, "Another device is pairing with this Mac."},
		"unreachable": {connect.ErrPairUnreachable, "Could not reach the pairing port on Home Mac. Open Pair a phone on the Mac first. If it is open, the Mac's firewall may be blocking it; you can add the key by hand."},
		"protocol":    {connect.ErrPairProtocol, "Home Mac sent something this app does not understand, so pairing stopped. Nothing was added."},
		"other":       {errors.New("reset"), "Pairing with Home Mac stopped. Nothing was added."},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			home := w.pairHost(t)
			w.pairer.err = c.err

			_, err := w.svc.PairBegin(t.Context(), home.ID())

			require.EqualError(t, err, c.want)
			w.pairer.err = nil
			_, err = w.svc.PairBegin(t.Context(), home.ID())
			require.NoError(t, err)
			_, err = w.svc.PairFinish(t.Context(), false)
			require.NoError(t, err)
		})
	}
}

func TestPairBegin_ASecondBeginWhileOneIsOpenIsRefusedWithoutDialling(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	_, err = w.svc.PairBegin(t.Context(), home.ID())

	require.EqualError(t, err, "Pairing is already open. Answer it first.")
	require.Len(t, w.pairer.hosts, 1)
}

func TestPairFinish_WithNothingOpenOrAnswerTwiceIsRefused(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	_, err := w.svc.PairFinish(t.Context(), true)
	require.EqualError(t, err, "No pairing is waiting for your answer.")

	_, err = w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.EqualError(t, err, "No pairing is waiting for your answer.")
}

func TestPairFinish_APinThatCannotBeSavedStopsBeforeTheMacIsToldSameNumber(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	w.hosts.keepErr = errors.New("disk full")

	_, err = w.svc.PairFinish(t.Context(), true)

	require.ErrorContains(t, err, "disk full")
	require.Empty(t, w.pairer.confirmations())
	_, err = w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)
}

func TestPairFinish_AnAnswerAfterTheMacsWindowRanOutIsRefusedAndPinsNothing(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)

	w.pairer.closeWindow()
	_, err = w.svc.PairFinish(t.Context(), true)

	require.EqualError(t, err, "The Mac's pairing window ran out before you answered. Open Pair a phone on the Mac and try again.")
	_, ok := w.svc.PinnedKey(t.Context(), home.ID())
	require.False(t, ok)
	_, err = w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	_, err = w.svc.PairFinish(t.Context(), false)
	require.NoError(t, err)
}

func TestPair_AbandonedSessionsAreCancelledSoNoGoroutineOrSocketIsLeft(t *testing.T) {
	for name, abandon := range map[string]func(w world, home domain.SavedHost){
		"disconnect all": func(w world, _ domain.SavedHost) { w.svc.DisconnectAll() },
		"pair cancel":    func(w world, _ domain.SavedHost) { w.svc.PairCancel() },
		"pair again":     func(w world, _ domain.SavedHost) { require.NoError(t, w.svc.PairAgain(context.Background())) },
		"remove host": func(w world, home domain.SavedHost) {
			require.NoError(t, w.svc.RemoveHost(context.Background(), home.ID()))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			home := w.pairHost(t)
			other := w.add(t, "Other Mac", "other.example")
			w.pairer.exited = make(chan struct{})
			_, err := w.svc.PairBegin(t.Context(), home.ID())
			require.NoError(t, err)

			abandon(w, home)

			select {
			case <-w.pairer.exited:
			default:
				t.Fatal("the pairing goroutine was still running when the abandoning call returned")
			}
			_, err = w.svc.PairFinish(t.Context(), true)
			require.EqualError(t, err, "No pairing is waiting for your answer.")
			w.pairer.exited = nil
			_, err = w.svc.PairBegin(t.Context(), other.ID())
			require.NoError(t, err)
			w.svc.PairCancel()
		})
	}
}

func TestPairBegin_ACallThatIsCancelledWhileTheDialWaitsLeavesNothingBehind(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	w.pairer.holdOpen = true
	w.pairer.exited = make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-w.pairer.entered
		cancel()
	}()

	_, err := w.svc.PairBegin(ctx, home.ID())

	require.ErrorIs(t, err, context.Canceled)
	select {
	case <-w.pairer.exited:
	default:
		t.Fatal("the pairing goroutine was still running")
	}
	w.pairer.holdOpen = false
	w.pairer.exited = nil
	_, err = w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	w.svc.PairCancel()
}

func TestPairFinish_ACallCancelledWhileTheMacDecidesEndsTheSessionButTheMatchedPinStays(t *testing.T) {
	w := newWorld()
	home := w.pairHost(t)
	w.pairer.result = "hold"
	w.pairer.exited = make(chan struct{})
	_, err := w.svc.PairBegin(t.Context(), home.ID())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	_, err = w.svc.PairFinish(ctx, true)

	require.ErrorIs(t, err, context.Canceled)
	<-w.pairer.exited
	pinned, ok := w.svc.PinnedKey(t.Context(), home.ID())
	require.True(t, ok)
	require.Equal(t, pinEd25519, pinned)
}
