package pairnet_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
)

const (
	testKeyLine  = "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBOt9MWX3B5jhe+ORlGNpp6kDM/MrsPwrDCzQJ4WuuBLrUqP1Ahi1/S7LGerBG8JE1wn5n2c8PZznQ+c2o0fLulc= pair-test-1"
	waitLong     = 5 * time.Second
	waitQuick    = 60 * time.Millisecond
	quickWindows = 50 * time.Millisecond
)

func testKey(t *testing.T) domain.PhoneKey {
	t.Helper()
	key, err := domain.ParsePhoneKey(testKeyLine)
	require.NoError(t, err)
	return key
}

type fakeHandler struct {
	mu         sync.Mutex
	offer      domain.PairOffer
	helloFails int
	hellos     int
	peers      []string
	commit     []byte
	reveals    int
	code       string
	confirms   []bool
	result     chan string
	autoResult string
	silent     bool
}

func newFakeHandler() *fakeHandler {
	offer := goodOffer().PairOffer
	return &fakeHandler{offer: offer, result: make(chan string, 1)}
}

func (h *fakeHandler) Hello(commit []byte, peer string) (domain.PairOffer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.hellos++
	h.peers = append(h.peers, peer)
	if h.helloFails > 0 {
		h.helloFails--
		return domain.PairOffer{}, errors.New("not now")
	}
	h.commit = commit
	return h.offer, nil
}

func (h *fakeHandler) Reveal(r pairnet.Reveal) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.reveals++
	key, err := domain.ParsePhoneKey(r.Key)
	if err != nil {
		return "", err
	}
	h.code = domain.PairCode(r.PhoneNonce, h.offer.MacNonce, key, h.offer.User, h.offer.HostKeys)
	return h.code, nil
}

func (h *fakeHandler) Confirm(match bool) {
	h.mu.Lock()
	h.confirms = append(h.confirms, match)
	status, silent := h.autoResult, h.silent
	h.mu.Unlock()
	switch {
	case silent:
	case status != "":
		h.result <- status
	case match:
		h.result <- pairnet.ResultAdded
	default:
		h.result <- pairnet.ResultDeclined
	}
}

func (h *fakeHandler) Result() <-chan string { return h.result }

func (h *fakeHandler) seen() (hellos, reveals int, code string, confirms []bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.hellos, h.reveals, h.code, append([]bool(nil), h.confirms...)
}

type served struct {
	addr string
	done chan error
}

func serve(t *testing.T, h pairnet.Handler, d pairnet.Deadlines) served {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- pairnet.Serve(ctx, listener, h, d) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(waitLong):
			t.Error("Serve did not return after its context ended")
		}
	})
	return served{addr: listener.Addr().String(), done: done}
}

func (s served) ended(t *testing.T) error {
	t.Helper()
	select {
	case err := <-s.done:
		s.done <- err
		return err
	case <-time.After(waitLong):
		t.Fatal("Serve did not end")
		return nil
	}
}

func (s served) stillListening(t *testing.T) {
	t.Helper()
	select {
	case err := <-s.done:
		t.Fatalf("Serve ended: %v", err)
	case <-time.After(waitQuick):
	}
}

type rawPeer struct {
	conn net.Conn
	r    *bufio.Reader
}

func dialRaw(t *testing.T, addr string) rawPeer {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, conn.SetDeadline(time.Now().Add(waitLong)))
	return rawPeer{conn: conn, r: bufio.NewReader(conn)}
}

func (p rawPeer) send(t *testing.T, f pairnet.Frame) {
	t.Helper()
	require.NoError(t, pairnet.WriteFrame(p.conn, f))
}

func (p rawPeer) read(t *testing.T) pairnet.Frame {
	t.Helper()
	f, err := pairnet.ReadFrame(p.r, pairnet.MaxFrameBytes)
	require.NoError(t, err)
	return f
}

func (p rawPeer) expectClosed(t *testing.T) {
	t.Helper()
	_, err := pairnet.ReadFrame(p.r, pairnet.MaxFrameBytes)
	require.Error(t, err)
	var netErr net.Error
	require.False(t, errors.As(err, &netErr) && netErr.Timeout(), "the connection was left open")
}

func (p rawPeer) helloAndOffer(t *testing.T, key domain.PhoneKey, phoneNonce []byte) pairnet.Offer {
	t.Helper()
	p.send(t, pairnet.Hello{Commit: domain.PairCommit(key, phoneNonce)})
	offer, ok := p.read(t).(pairnet.Offer)
	require.True(t, ok)
	return offer
}

func quickDeadlines() pairnet.Deadlines {
	return pairnet.Deadlines{Hello: quickWindows, Reveal: quickWindows, Confirm: quickWindows, Result: quickWindows}
}

func pairHonestly(t *testing.T, addr string, match bool) (pairnet.Outcome, string, error) {
	t.Helper()
	var shown string
	outcome, err := pairnet.Pair(context.Background(), addr, testKey(t), func(code string, _ domain.PairOffer) (bool, error) {
		shown = code
		return match, nil
	})
	return outcome, shown, err
}

func TestServe_AnHonestExchangeShowsTheSameNumberOnBothEnds(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	outcome, phoneCode, err := pairHonestly(t, s.addr, true)
	require.NoError(t, err)
	require.NoError(t, s.ended(t))

	hellos, reveals, macCode, confirms := h.seen()
	require.Equal(t, 1, hellos)
	require.Equal(t, 1, reveals)
	require.Len(t, phoneCode, domain.PairCodeDigits)
	require.Equal(t, macCode, phoneCode)
	require.Equal(t, []bool{true}, confirms)
	require.Equal(t, pairnet.ResultAdded, outcome.Result)
	require.Equal(t, h.offer, outcome.Offer)
	require.Equal(t, sha256.Size, len(h.commit))
}

func TestServe_ThePhoneSayingTheNumbersDifferEndsWithoutAnAddedResult(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	outcome, _, err := pairHonestly(t, s.addr, false)
	require.NoError(t, err)
	require.Empty(t, outcome.Result)
	require.NoError(t, s.ended(t))
	_, _, _, confirms := h.seen()
	require.Equal(t, []bool{false}, confirms)
}

func TestServe_ASecondConnectionGetsBusyAndTheFirstIsUndisturbed(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	first := dialRaw(t, s.addr)
	second := dialRaw(t, s.addr)
	require.Equal(t, pairnet.Busy{}, second.read(t))
	second.expectClosed(t)

	offer := first.helloAndOffer(t, testKey(t), nonce(4))
	require.Equal(t, h.offer, offer.PairOffer)
	hellos, _, _, _ := h.seen()
	require.Equal(t, 1, hellos)
}

func TestServe_GarbageBeforeTheOfferClosesTheConnectionAndTheWindowStaysOpen(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	garbage := dialRaw(t, s.addr)
	_, err := garbage.conn.Write([]byte("GET / HTTP/1.1\r\n\r\n"))
	require.NoError(t, err)
	garbage.expectClosed(t)
	s.stillListening(t)

	_, phoneCode, err := pairHonestly(t, s.addr, true)
	require.NoError(t, err)
	require.NoError(t, s.ended(t))
	_, _, macCode, _ := h.seen()
	require.Equal(t, macCode, phoneCode)
}

func TestServe_AHelloTheHandlerRefusesClosesTheConnectionAndTheWindowStaysOpen(t *testing.T) {
	h := newFakeHandler()
	h.helloFails = 1
	s := serve(t, h, pairnet.DefaultDeadlines())

	refused := dialRaw(t, s.addr)
	refused.send(t, pairnet.Hello{Commit: commit(1)})
	refused.expectClosed(t)
	s.stillListening(t)

	_, _, err := pairHonestly(t, s.addr, true)
	require.NoError(t, err)
	require.NoError(t, s.ended(t))
}

func TestServe_ASilentConnectionIsClosedAfterTheHelloDeadlineAndTheWindowStaysOpen(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.Deadlines{Hello: quickWindows})

	silent := dialRaw(t, s.addr)
	silent.expectClosed(t)
	s.stillListening(t)

	_, _, err := pairHonestly(t, s.addr, true)
	require.NoError(t, err)
	require.NoError(t, s.ended(t))
}

func TestServe_ADeviceThatLeavesAfterTheOfferEndsTheWindow(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	leaver := dialRaw(t, s.addr)
	leaver.helloAndOffer(t, testKey(t), nonce(4))
	require.NoError(t, leaver.conn.Close())

	require.ErrorIs(t, s.ended(t), pairnet.ErrLeftBeforeCompare)
	_, reveals, _, _ := h.seen()
	require.Zero(t, reveals)
}

func TestServe_ReconnectingAfterTheOfferIsRefusedSoTheNumberCannotBeGroundOut(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	first := dialRaw(t, s.addr)
	first.helloAndOffer(t, testKey(t), nonce(4))
	whileOpen, err := net.DialTimeout("tcp", s.addr, time.Second)
	if err == nil {
		_ = whileOpen.Close()
	}
	require.Error(t, err, "a connection was accepted while the offer was out")
	require.NoError(t, first.conn.Close())
	require.ErrorIs(t, s.ended(t), pairnet.ErrLeftBeforeCompare)

	for attempt := 2; attempt <= 4; attempt++ {
		conn, err := net.DialTimeout("tcp", s.addr, time.Second)
		if err == nil {
			_ = conn.Close()
		}
		require.Error(t, err, "attempt %d reached the Mac after the offer", attempt)
	}
	hellos, _, _, _ := h.seen()
	require.Equal(t, 1, hellos)
}

func TestServe_ARevealThatNeverComesEndsTheWindow(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.Deadlines{Reveal: quickWindows})

	slow := dialRaw(t, s.addr)
	slow.helloAndOffer(t, testKey(t), nonce(4))

	require.ErrorIs(t, s.ended(t), pairnet.ErrLeftBeforeCompare)
	slow.expectClosed(t)
}

func TestServe_AnythingButARevealAfterTheOfferEndsTheWindow(t *testing.T) {
	wires := map[string]string{
		"a second hello":         frameLine(t, pairnet.Hello{Commit: commit(1)}),
		"a confirm":              frameLine(t, pairnet.Confirm{Match: true}),
		"a result":               frameLine(t, pairnet.Result{Status: pairnet.ResultAdded}),
		"an offer":               frameLine(t, goodOffer()),
		"a busy":                 frameLine(t, pairnet.Busy{}),
		"a reveal with no nonce": "{\"v\":1,\"type\":\"reveal\",\"key\":\"k\"}\n",
		"garbage":                "garbage\n",
	}
	for name, wire := range wires {
		t.Run(name, func(t *testing.T) {
			h := newFakeHandler()
			s := serve(t, h, pairnet.DefaultDeadlines())
			peer := dialRaw(t, s.addr)
			peer.helloAndOffer(t, testKey(t), nonce(4))
			_, err := peer.conn.Write([]byte(wire))
			require.NoError(t, err)
			require.ErrorIs(t, s.ended(t), pairnet.ErrLeftBeforeCompare)
			_, reveals, _, _ := h.seen()
			require.Zero(t, reveals)
		})
	}
}

func frameLine(t *testing.T, f pairnet.Frame) string {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, pairnet.WriteFrame(&buf, f))
	return buf.String()
}

func TestServe_ARevealThatDoesNotMatchTheCommitEndsTheWindowWithoutShowingANumber(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: testKeyLine, PhoneNonce: nonce(5)})

	require.ErrorIs(t, s.ended(t), pairnet.ErrCommitMismatch)
	_, reveals, _, _ := h.seen()
	require.Zero(t, reveals)
}

func TestServe_ARevealOfAnotherKeyThanCommittedEndsTheWindow(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: "ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBCPviDb7fmDZFQwzF+QELx9yphYpZ4MEd7zWwqkubPkKPO+r9FElquvaeQ0SjoRjca1osZH8IiQobdwHjwVGUUI=", PhoneNonce: nonce(4)})

	require.ErrorIs(t, s.ended(t), pairnet.ErrCommitMismatch)
}

func TestServe_ARevealWithAKeyThatIsNotAKeyEndsTheWindow(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: "not a key", PhoneNonce: nonce(4)})

	require.ErrorIs(t, s.ended(t), pairnet.ErrCommitMismatch)
}

func TestServe_AConfirmThatNeverComesEndsTheWindow(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.Deadlines{Confirm: quickWindows})

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: testKeyLine, PhoneNonce: nonce(4)})

	require.ErrorIs(t, s.ended(t), pairnet.ErrLeftBeforeCompare)
	_, reveals, _, confirms := h.seen()
	require.Equal(t, 1, reveals)
	require.Empty(t, confirms)
}

func TestServe_AResultThatNeverComesIsSentAsExpired(t *testing.T) {
	h := newFakeHandler()
	h.silent = true
	s := serve(t, h, pairnet.Deadlines{Result: quickWindows})

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: testKeyLine, PhoneNonce: nonce(4)})
	peer.send(t, pairnet.Confirm{Match: true})

	require.Equal(t, pairnet.Result{Status: pairnet.ResultExpired}, peer.read(t))
	require.NoError(t, s.ended(t))
}

func TestServe_AStatusTheHandlerInventsIsSentAsFailed(t *testing.T) {
	h := newFakeHandler()
	h.autoResult = "surprise"
	s := serve(t, h, pairnet.DefaultDeadlines())

	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	peer.send(t, pairnet.Reveal{Key: testKeyLine, PhoneNonce: nonce(4)})
	peer.send(t, pairnet.Confirm{Match: true})

	require.Equal(t, pairnet.Result{Status: pairnet.ResultFailed}, peer.read(t))
}

func TestServe_TheContextEndingStopsListeningAndReturnsItsError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- pairnet.Serve(ctx, listener, newFakeHandler(), pairnet.DefaultDeadlines()) }()

	held := dialRaw(t, addr)
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(waitLong):
		t.Fatal("Serve did not return")
	}
	held.expectClosed(t)
	_, err = net.DialTimeout("tcp", addr, time.Second)
	require.Error(t, err)
}

func TestServe_TheHandlerSeesThePeerAddress(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())
	peer := dialRaw(t, s.addr)
	peer.helloAndOffer(t, testKey(t), nonce(4))
	h.mu.Lock()
	defer h.mu.Unlock()
	require.Equal(t, []string{peer.conn.LocalAddr().String()}, h.peers)
}

func TestServe_RelayEditingTheHostKeysLeavesDifferentNumbersOnTheTwoEnds(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())
	relayAddr := relay(t, s.addr, func(o *pairnet.Offer) {
		o.HostKeys = []string{pin("ssh-ed25519", 1)}
	})

	_, phoneCode, err := pairHonestly(t, relayAddr, true)
	require.NoError(t, err)
	_, _, macCode, _ := h.seen()
	require.Len(t, macCode, domain.PairCodeDigits)
	require.Len(t, phoneCode, domain.PairCodeDigits)
	require.NotEqual(t, macCode, phoneCode)
}

func TestServe_RelayEditingTheUserLeavesDifferentNumbersOnTheTwoEnds(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())
	relayAddr := relay(t, s.addr, func(o *pairnet.Offer) { o.User = "mallory" })

	_, phoneCode, err := pairHonestly(t, relayAddr, true)
	require.NoError(t, err)
	_, _, macCode, _ := h.seen()
	require.NotEqual(t, macCode, phoneCode)
}

func TestServe_ARelayThatEditsNothingChangesNothing(t *testing.T) {
	h := newFakeHandler()
	s := serve(t, h, pairnet.DefaultDeadlines())
	relayAddr := relay(t, s.addr, func(*pairnet.Offer) {})

	_, phoneCode, err := pairHonestly(t, relayAddr, true)
	require.NoError(t, err)
	_, _, macCode, _ := h.seen()
	require.Equal(t, macCode, phoneCode)
}

func relay(t *testing.T, macAddr string, edit func(*pairnet.Offer)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var open sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		open.Wait()
	})
	open.Go(func() {
		phone, err := listener.Accept()
		if err != nil {
			return
		}
		defer phone.Close()
		mac, err := net.Dial("tcp", macAddr)
		if err != nil {
			return
		}
		defer mac.Close()
		var pipes sync.WaitGroup
		pipes.Go(func() {
			defer mac.Close()
			_, _ = io.Copy(mac, phone)
		})
		macReader := bufio.NewReader(mac)
		for {
			frame, err := pairnet.ReadFrame(macReader, pairnet.MaxFrameBytes)
			if err != nil {
				break
			}
			if offer, ok := frame.(pairnet.Offer); ok {
				edit(&offer)
				frame = offer
			}
			if pairnet.WriteFrame(phone, frame) != nil {
				break
			}
		}
		_ = phone.Close()
		pipes.Wait()
	})
	return listener.Addr().String()
}
