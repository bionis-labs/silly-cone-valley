package bridges

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

type fixedProbe struct{ pins []string }

func (p fixedProbe) HostKeys(context.Context) ([]string, error) { return p.pins, nil }

func pairFixture(t *testing.T) (*pairing.Service, *phones.Service, string, *pairListener) {
	t.Helper()
	home := t.TempDir()
	cfg := phoneConfig(t, map[string]string{})
	cfg.Home = home
	keys, host := newPhones(cfg)
	require.NoError(t, host.listen(52000, appScvd))
	listener := &pairListener{addr: "127.0.0.1:0"}
	service := newPairing(keys, fixedProbe{pins: pairingPins}, listener, "alex")
	t.Cleanup(func() { service.Close(); listener.wait() })
	return service, keys, home, listener
}

var pairingPins = []string{"ssh-ed25519 SHA256:" + strings.Repeat("A", 43)}

func TestPairing_ARealPhoneAndTheEnginesListenerAgreeOnTheNumberAndTheKeyIsWrittenOnce(t *testing.T) {
	service, _, home, _ := pairFixture(t)
	key, err := domain.ParsePhoneKey(phoneKeyRaw)
	require.NoError(t, err)
	started, err := service.Start(t.Context())
	require.NoError(t, err)
	require.NotZero(t, started.Port)

	shown := make(chan string, 1)
	outcomes := make(chan pairnet.Outcome, 1)
	failed := make(chan error, 1)
	go func() {
		outcome, err := pairnet.Pair(t.Context(), net.JoinHostPort("127.0.0.1", strconv.Itoa(started.Port)), key, func(code string, _ domain.PairOffer) (bool, error) {
			shown <- code
			return true, nil
		})
		outcomes <- outcome
		failed <- err
	}()

	phoneCode := <-shown
	var snap pairing.Snapshot
	eventually.Until(t, func() bool {
		snap = service.Snapshot()
		return snap.State == pairing.StatePhoneConfirmed
	}, 3*time.Second, 5*time.Millisecond)
	require.Equal(t, phoneCode, snap.Code)

	result, err := service.Allow(t.Context(), snap.Session, snap.Code, phones.Input{Port: 52000, Command: "/usr/bin/env '" + appScvd + "' open"})
	require.NoError(t, err)
	require.True(t, result.Added)
	require.NoError(t, <-failed)
	require.Equal(t, "added", (<-outcomes).Result)
	written, err := os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(written), "ecdsa-sha2-nistp256"))
}

func TestPairing_APortThatIsTakenGivesTheSentenceAndLeavesNothingOpen(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer taken.Close()
	service, _, _, listener := pairFixture(t)
	listener.addr = taken.Addr().String()

	_, err = service.Start(t.Context())

	conflict, ok := errors.AsType[*domain.ConflictError](err)
	require.True(t, ok)
	require.Equal(t, "Port 22822 is in use, so this Mac cannot listen for a phone.", conflict.Reason)
	require.Equal(t, pairing.StateOff, service.Snapshot().State)
}

func TestPairing_TheEngineListensOnThePairingPortOnEveryInterface(t *testing.T) {
	require.Equal(t, ":22822", newPairListener().addr)
}

func TestPairing_ServeEndingsMapToTheUseCaseEndings(t *testing.T) {
	cases := map[string]struct {
		err  error
		want pairing.End
	}{
		"full exchange": {nil, pairing.EndDone},
		"left":          {pairnet.ErrLeftBeforeCompare, pairing.EndLeft},
		"left wrapped":  {errors.Join(errors.New("x"), pairnet.ErrLeftBeforeCompare), pairing.EndLeft},
		"commit":        {pairnet.ErrCommitMismatch, pairing.EndCommit},
		"cancelled":     {context.Canceled, pairing.EndHalted},
		"deadline":      {context.DeadlineExceeded, pairing.EndHalted},
		"handler":       {errors.New("refused"), pairing.EndFailed},
	}
	for name, tt := range cases {
		require.Equal(t, tt.want, endOf(tt.err), name)
	}
}

func TestPairing_TheResultWordsTheUseCaseSendsAreTheOnesTheWireKnows(t *testing.T) {
	require.Equal(t, []string{pairnet.ResultAdded, pairnet.ResultAlready, pairnet.ResultDeclined, pairnet.ResultFailed, pairnet.ResultExpired},
		[]string{pairing.ResultAdded, pairing.ResultAlready, pairing.ResultDeclined, pairing.ResultFailed, pairing.ResultExpired})
}

func TestPhones_TwoWritesOfTheSameKeyAtOnceLeaveOneLineInTheRealFile(t *testing.T) {
	_, keys, home, _ := pairFixture(t)
	in := phones.Input{PublicKey: phoneKeyRaw, Port: 52000, Command: "/usr/bin/env '" + appScvd + "' open"}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			_, err := keys.Authorize(context.Background(), in)
			require.NoError(t, err)
		})
	}
	group.Wait()

	written, err := os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(string(written), "\n"))
}
