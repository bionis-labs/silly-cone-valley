//go:build !android

package mobilelink

import (
	"context"
	"net"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const (
	pairerBlob = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="
	pairerPin  = "ssh-ed25519 SHA256:O8Z0tUIsDnYGwoW5D0FkQvJm3Zl3XhlcJ0vWb5Rk7aA"
)

type macHandler struct {
	mu       sync.Mutex
	confirms []bool
	result   chan string
}

func (h *macHandler) Hello([]byte, string) (domain.PairOffer, error) {
	return domain.PairOffer{MacNonce: make([]byte, 16), HostKeys: []string{pairerPin}, User: "alex", Seconds: 30}, nil
}

func (h *macHandler) Reveal(pairnet.Reveal) (string, error) { return "123456", nil }

func (h *macHandler) Confirm(match bool) {
	h.mu.Lock()
	h.confirms = append(h.confirms, match)
	h.mu.Unlock()
	if match {
		h.result <- "added"
	}
}

func (h *macHandler) Result() <-chan string { return h.result }

func serveMac(t *testing.T, h pairnet.Handler) netPairer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = pairnet.Serve(ctx, listener, h, pairnet.Deadlines{})
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return netPairer{port: listener.Addr().(*net.TCPAddr).Port}
}

func phoneKey(t *testing.T) domain.PhoneKey {
	t.Helper()
	key, err := domain.ParsePhoneKey("ecdsa-sha2-nistp256 " + pairerBlob + " scv-phone")
	require.NoError(t, err)
	return key
}

func TestNetPairer_AnHonestRunGivesTheNumberTheOfferAndTheMacsResult(t *testing.T) {
	handler := &macHandler{result: make(chan string, 1)}
	pairer := serveMac(t, handler)

	report, err := pairer.Pair(t.Context(), "127.0.0.1", phoneKey(t), func(_ context.Context, code string, offer domain.PairOffer) (bool, error) {
		require.Len(t, code, domain.PairCodeDigits)
		require.Equal(t, []string{pairerPin}, offer.HostKeys)
		return true, nil
	})

	require.NoError(t, err)
	require.Equal(t, "added", report.Result)
	require.Equal(t, "alex", report.Offer.User)
	require.Equal(t, []bool{true}, handler.confirms)
}

func TestNetPairer_AnIPv6HostGetsBracketsBeforeThePort(t *testing.T) {
	listener, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skip("no IPv6 loopback here")
	}
	require.NoError(t, listener.Close())
	port := listener.Addr().(*net.TCPAddr).Port

	_, err = netPairer{port: port}.Pair(t.Context(), "::1", phoneKey(t), func(context.Context, string, domain.PairOffer) (bool, error) { return true, nil })

	require.ErrorIs(t, err, connect.ErrPairUnreachable)
	require.ErrorContains(t, err, "[::1]:"+strconv.Itoa(port))
}

func TestNetPairer_ADeadPortIsTheUnreachableSentinel(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := closed.Addr().(*net.TCPAddr).Port
	require.NoError(t, closed.Close())

	_, err = netPairer{port: port}.Pair(t.Context(), "127.0.0.1", phoneKey(t), func(context.Context, string, domain.PairOffer) (bool, error) { return true, nil })

	require.ErrorIs(t, err, connect.ErrPairUnreachable)
}

func TestNetPairer_ASecondDeviceGetsTheBusySentinel(t *testing.T) {
	pairer := serveMac(t, &macHandler{result: make(chan string, 1)})
	holder, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(pairer.port)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = holder.Close() })

	_, err = pairer.Pair(t.Context(), "127.0.0.1", phoneKey(t), func(context.Context, string, domain.PairOffer) (bool, error) { return true, nil })

	require.ErrorIs(t, err, connect.ErrPairBusy)
}
