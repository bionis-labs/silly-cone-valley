package pairnet_test

import (
	"bufio"
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
)

type fakeMac struct {
	addr string
	mu   sync.Mutex
	got  []pairnet.Frame
	done chan struct{}
}

func (m *fakeMac) frames() []pairnet.Frame {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]pairnet.Frame(nil), m.got...)
}

func fakeMacThat(t *testing.T, script func(peer rawPeer, record func(pairnet.Frame))) *fakeMac {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	mac := &fakeMac{addr: listener.Addr().String(), done: make(chan struct{})}
	go func() {
		defer close(mac.done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(waitLong))
		script(rawPeer{conn: conn, r: bufio.NewReader(conn)}, func(f pairnet.Frame) {
			mac.mu.Lock()
			defer mac.mu.Unlock()
			mac.got = append(mac.got, f)
		})
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-mac.done
	})
	return mac
}

func readInto(peer rawPeer, record func(pairnet.Frame)) (pairnet.Frame, bool) {
	f, err := pairnet.ReadFrame(peer.r, pairnet.MaxFrameBytes)
	if err != nil {
		return nil, false
	}
	record(f)
	return f, true
}

func TestPair_ABusyMacIsReportedAsBusy(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, pairnet.Busy{})
	})
	_, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) {
		t.Error("the number was shown")
		return false, nil
	})
	require.ErrorIs(t, err, pairnet.ErrBusy)
}

func TestPair_ANothingListeningAddressIsReportedAsUnreachable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	_, err = pairnet.Pair(context.Background(), addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return true, nil })
	require.ErrorIs(t, err, pairnet.ErrUnreachable)
}

func TestPair_AnOfferThatBreaksTheRulesIsRefusedBeforeAnyNumberIsShown(t *testing.T) {
	bad := goodOffer()
	bad.HostKeys = append(bad.HostKeys, pin("ssh-rsa", 1), pin("ssh-rsa", 2))
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, bad)
		readInto(peer, record)
	})
	_, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) {
		t.Error("the number was shown")
		return false, nil
	})
	require.ErrorIs(t, err, domain.ErrInvalid)
	<-mac.done
	require.Len(t, mac.frames(), 1)
}

func TestPair_ARevealIsSentOnlyAfterTheOfferAndCarriesTheKeyAndTheCommittedNonce(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, goodOffer())
		readInto(peer, record)
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, pairnet.Result{Status: pairnet.ResultAlready})
	})
	outcome, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return true, nil })
	require.NoError(t, err)
	require.Equal(t, pairnet.ResultAlready, outcome.Result)
	<-mac.done

	frames := mac.frames()
	require.Len(t, frames, 3)
	hello, ok := frames[0].(pairnet.Hello)
	require.True(t, ok)
	reveal, ok := frames[1].(pairnet.Reveal)
	require.True(t, ok)
	require.Equal(t, pairnet.Confirm{Match: true}, frames[2])
	require.Equal(t, testKeyLine, reveal.Key)
	require.Equal(t, hello.Commit, domain.PairCommit(testKey(t), reveal.PhoneNonce))
}

func TestPair_EachRunUsesAFreshNonce(t *testing.T) {
	nonces := map[string]bool{}
	for range 2 {
		mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
			readInto(peer, record)
			_ = pairnet.WriteFrame(peer.conn, goodOffer())
			readInto(peer, record)
		})
		_, _ = pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return false, nil })
		<-mac.done
		reveal, ok := mac.frames()[1].(pairnet.Reveal)
		require.True(t, ok)
		nonces[string(reveal.PhoneNonce)] = true
	}
	require.Len(t, nonces, 2)
}

func TestPair_ThePhoneDoesNotWaitForAResultAfterSayingTheNumbersDiffer(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, goodOffer())
		readInto(peer, record)
		readInto(peer, record)
		readInto(peer, record)
	})
	started := time.Now()
	outcome, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return false, nil })
	require.NoError(t, err)
	require.Empty(t, outcome.Result)
	require.Less(t, time.Since(started), waitLong/2)
	require.Equal(t, goodOffer().PairOffer, outcome.Offer)
}

func TestPair_AMacThatNeverAnswersAfterAMatchLeavesTheOfferToPinAndSaysNoResult(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, goodOffer())
		readInto(peer, record)
		readInto(peer, record)
	})
	outcome, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return true, nil })
	require.ErrorIs(t, err, pairnet.ErrNoResult)
	require.Equal(t, goodOffer().PairOffer, outcome.Offer)
	require.Empty(t, outcome.Result)
}

func TestPair_AMacThatSendsNoOfferInTimeIsAnError(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		readInto(peer, record)
	})
	_, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return true, nil }, pairnet.WithOfferTimeout(quickWindows))
	require.Error(t, err)
	require.False(t, errors.Is(err, pairnet.ErrBusy))
}

func TestPair_AFailingOnCodeEndsThePairingWithItsError(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, goodOffer())
		readInto(peer, record)
		readInto(peer, record)
	})
	cancelled := errors.New("owner closed the page")
	_, err := pairnet.Pair(context.Background(), mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) { return false, cancelled })
	require.ErrorIs(t, err, cancelled)
	<-mac.done
	frames := mac.frames()
	require.Len(t, frames, 2)
	_, isConfirm := frames[len(frames)-1].(pairnet.Confirm)
	require.False(t, isConfirm)
}

func TestPair_TheContextEndingStopsAWaitingPairing(t *testing.T) {
	mac := fakeMacThat(t, func(peer rawPeer, record func(pairnet.Frame)) {
		readInto(peer, record)
		_ = pairnet.WriteFrame(peer.conn, goodOffer())
		readInto(peer, record)
		readInto(peer, record)
	})
	ctx, cancel := context.WithCancel(context.Background())
	_, err := pairnet.Pair(ctx, mac.addr, testKey(t), func(string, domain.PairOffer) (bool, error) {
		cancel()
		<-ctx.Done()
		return true, nil
	})
	require.Error(t, err)
}
