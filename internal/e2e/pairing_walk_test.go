package e2e_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/pairnet"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const phoneKeyType = "ecdsa-sha2-nistp256"

func phoneKeyBlob(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	point, err := key.PublicKey.Bytes()
	require.NoError(t, err)
	var wire []byte
	for _, field := range [][]byte{[]byte(phoneKeyType), []byte("nistp256"), point} {
		wire = binary.BigEndian.AppendUint32(wire, uint32(len(field)))
		wire = append(wire, field...)
	}
	return base64.StdEncoding.EncodeToString(wire)
}

type fixedHostKeys []string

func (f fixedHostKeys) HostKeys(context.Context) ([]string, error) { return f, nil }

func walkPin(fill byte) string {
	digest := make([]byte, 32)
	for i := range digest {
		digest[i] = fill
	}
	return "ssh-ed25519 SHA256:" + base64.RawStdEncoding.EncodeToString(digest)
}

type pairingWorld struct {
	w        *taskWorld
	a        *api
	keysFile string
	host     struct {
		Port    int    `json:"port"`
		Command string `json:"command"`
	}
	phoneKey domain.PhoneKey
	keyLine  string
}

type pairingShot struct {
	State   string `json:"state"`
	Session string `json:"session"`
	Code    string `json:"code"`
	Port    int    `json:"port"`
	Reason  string `json:"reason"`
	Peer    string `json:"peer"`
}

func newPairingWorld(t *testing.T) *pairingWorld {
	t.Helper()
	w := newTaskWorldOpts(t, false, nil, []bridges.Option{bridges.WithPairingListenAddress("127.0.0.1:0"), bridges.WithPairingProbe(fixedHostKeys{walkPin(7)})})
	a := serveAPI(t, w)
	address, err := url.Parse(a.base)
	require.NoError(t, err)
	port, err := strconv.Atoi(address.Port())
	require.NoError(t, err)
	require.NoError(t, w.b.Listening(port, filepath.Join(t.TempDir(), "scvd")))
	p := &pairingWorld{w: w, a: a, keysFile: filepath.Join(w.cfg.Home, ".ssh", "authorized_keys")}
	a.get("/api/v1/snapshot/phone-host", &p.host)
	p.keyLine = phoneKeyType + " " + phoneKeyBlob(t) + " alex-phone"
	p.phoneKey, err = domain.ParsePhoneKey(p.keyLine)
	require.NoError(t, err)
	return p
}

func (p *pairingWorld) snapshot() pairingShot {
	p.a.t.Helper()
	var shot pairingShot
	p.a.get("/api/v1/snapshot/phone-pairing", &shot)
	return shot
}

func (p *pairingWorld) start() pairingShot {
	p.a.t.Helper()
	var started struct {
		Result pairingShot `json:"result"`
	}
	require.NoError(p.a.t, json.Unmarshal(p.a.ok("phone.pair_start", "{}"), &started))
	require.Equal(p.a.t, "listening", started.Result.State)
	return started.Result
}

func (p *pairingWorld) awaitState(state string) pairingShot {
	p.a.t.Helper()
	var shot pairingShot
	eventually.Until(p.a.t, func() bool { shot = p.snapshot(); return shot.State == state }, 5*time.Second, 5*time.Millisecond, "the pairing never reached "+state)
	return shot
}

type phoneRun struct {
	shown   chan string
	outcome chan pairnet.Outcome
	err     chan error
}

func (p *pairingWorld) phone(addr string, match bool) *phoneRun {
	run := &phoneRun{shown: make(chan string, 1), outcome: make(chan pairnet.Outcome, 1), err: make(chan error, 1)}
	go func() {
		outcome, err := pairnet.Pair(context.Background(), addr, p.phoneKey, func(code string, _ domain.PairOffer) (bool, error) {
			run.shown <- code
			return match, nil
		})
		run.outcome <- outcome
		run.err <- err
	}()
	return run
}

func (p *pairingWorld) allowPayload(shot pairingShot) string {
	return fmt.Sprintf(`{"session":%q,"code":%q,"port":%d,"command":%q}`, shot.Session, shot.Code, p.host.Port, p.host.Command)
}

func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("nothing arrived")
		var zero T
		return zero
	}
}

func TestPairingWalk_BothSidesSeeOneNumberAndTheKeyIsWrittenOnlyAfterTheOwnersAllow(t *testing.T) {
	t.Parallel()
	p := newPairingWorld(t)
	started := p.start()
	phone := p.phone(net.JoinHostPort("127.0.0.1", strconv.Itoa(started.Port)), true)

	phoneCode := receive(t, phone.shown)
	confirmed := p.awaitState("phoneConfirmed")

	require.Equal(t, phoneCode, confirmed.Code)
	require.Len(t, phoneCode, domain.PairCodeDigits)
	require.NotEmpty(t, confirmed.Peer)
	require.NoFileExists(t, p.keysFile)
	parked := p.a.parkKeyed("pair-allow-1", "phone.pair_allow", p.allowPayload(confirmed))
	wantLine := fmt.Sprintf("restrict,port-forwarding,permitopen=\"127.0.0.1:%d\",command=\"%s\" %s", p.host.Port, p.host.Command, p.keyLine)
	require.Contains(t, parked.Text, wantLine)
	require.Contains(t, parked.Text, "Allow only if the phone shows "+domain.SpacedPairCode(phoneCode)+".")
	require.NoFileExists(t, p.keysFile, "nothing is written while the card waits")
	require.NoDirExists(t, filepath.Dir(p.keysFile), "~/.ssh is not even made while the card waits")

	var added struct {
		Added bool `json:"added"`
	}
	require.NoError(t, json.Unmarshal(p.a.decideConfirmation(parked.ID, "allow"), &added))

	require.True(t, added.Added)
	outcome := receive(t, phone.outcome)
	require.NoError(t, receive(t, phone.err))
	require.Equal(t, "added", outcome.Result)
	require.Equal(t, []string{walkPin(7)}, outcome.Offer.HostKeys)
	require.NotEmpty(t, outcome.Offer.User)
	written, err := os.ReadFile(p.keysFile)
	require.NoError(t, err)
	require.Equal(t, wantLine+"\n", string(written))
	info, err := os.Stat(p.keysFile)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	require.Equal(t, "done", p.snapshot().State)
	require.Empty(t, p.a.openIDs())

	var listed struct {
		Phones []struct {
			Fingerprint string `json:"fingerprint"`
			Comment     string `json:"comment"`
		} `json:"phones"`
	}
	p.a.get("/api/v1/snapshot/phones", &listed)
	require.Len(t, listed.Phones, 1)
	removal := p.a.parkKeyed("phone-remove-1", "phone.remove", fmt.Sprintf(`{"fingerprint":%q}`, listed.Phones[0].Fingerprint))
	require.Contains(t, removal.Text, wantLine)
	after, err := os.ReadFile(p.keysFile)
	require.NoError(t, err)
	require.Equal(t, wantLine+"\n", string(after), "nothing is removed while the card waits")

	var removed struct {
		Removed int `json:"removed"`
	}
	require.NoError(t, json.Unmarshal(p.a.decideConfirmation(removal.ID, "allow"), &removed))

	require.Equal(t, 1, removed.Removed)
	gone, err := os.ReadFile(p.keysFile)
	require.NoError(t, err)
	require.Empty(t, string(gone))
	p.a.get("/api/v1/snapshot/phones", &listed)
	require.Empty(t, listed.Phones)
}

func relay(t *testing.T, mac string, swapped []string) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	go func() {
		phoneSide, err := ln.Accept()
		if err != nil {
			return
		}
		macSide, err := net.Dial("tcp", mac)
		if err != nil {
			phoneSide.Close()
			return
		}
		var done sync.WaitGroup
		pump := func(from, to net.Conn, change func(pairnet.Frame) pairnet.Frame) {
			defer done.Done()
			defer to.Close()
			reader := bufio.NewReader(from)
			for {
				frame, err := pairnet.ReadFrame(reader, pairnet.MaxFrameBytes)
				if err != nil {
					return
				}
				if err := pairnet.WriteFrame(to, change(frame)); err != nil {
					return
				}
			}
		}
		swap := func(f pairnet.Frame) pairnet.Frame {
			if offer, ok := f.(pairnet.Offer); ok {
				offer.HostKeys = swapped
				return offer
			}
			return f
		}
		same := func(f pairnet.Frame) pairnet.Frame { return f }
		done.Add(2)
		go pump(phoneSide, macSide, same)
		go pump(macSide, phoneSide, swap)
		done.Wait()
	}()
	return ln.Addr().String()
}

func TestPairingWalk_ARelayThatSwapsTheHostKeysMakesTheNumbersDifferAndTheOwnerWritesNothing(t *testing.T) {
	t.Parallel()
	p := newPairingWorld(t)
	started := p.start()
	viaRelay := relay(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(started.Port)), []string{walkPin(9)})
	phone := p.phone(viaRelay, true)

	phoneCode := receive(t, phone.shown)
	confirmed := p.awaitState("phoneConfirmed")

	require.NotEqual(t, phoneCode, confirmed.Code, "a changed host key list changes the number")
	parked := p.a.parkKeyed("pair-allow-1", "phone.pair_allow", p.allowPayload(confirmed))
	require.NoError(t, json.Unmarshal(p.a.decideConfirmation(parked.ID, "deny"), &struct{}{}))
	status, body := p.a.raw("phone.pair_cancel", "{}")
	require.Equal(t, http.StatusOK, status, "%s", body)

	require.NoFileExists(t, p.keysFile)
	require.Equal(t, "closed", p.awaitState("closed").State)
	require.Empty(t, p.a.openIDs())
}

func TestPairingWalk_ASecondWindowRefusesTheCardOfTheFirst(t *testing.T) {
	t.Parallel()
	p := newPairingWorld(t)
	first := p.start()
	phone := p.phone(net.JoinHostPort("127.0.0.1", strconv.Itoa(first.Port)), true)
	receive(t, phone.shown)
	confirmed := p.awaitState("phoneConfirmed")
	payload := p.allowPayload(confirmed)
	parked := p.a.parkKeyed("pair-allow-1", "phone.pair_allow", payload)

	status, body := p.a.raw("phone.pair_cancel", "{}")
	require.Equal(t, http.StatusOK, status, "%s", body)
	second := p.start()

	require.NotEqual(t, first.Session, second.Session)
	_, recent := p.a.confirmations()
	var closed confirmation
	for _, c := range recent {
		if c.ID == parked.ID {
			closed = c
		}
	}
	require.Equal(t, "closed", closed.State)
	require.Equal(t, "Pairing closed before you decided.", closed.Reason)
	status, body = p.a.raw("confirmation.decide", fmt.Sprintf(`{"confirmation_id":%q,"decision":"allow"}`, parked.ID))
	require.Equal(t, http.StatusConflict, status, "%s", body)
	status, body = p.a.raw("phone.pair_allow", payload)
	require.Equal(t, http.StatusConflict, status, "%s", body)
	require.True(t, strings.Contains(string(body), "Pairing closed before you decided."), "%s", body)
	require.NoFileExists(t, p.keysFile)
}
