package httpapi_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pairing"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	pairUser = "alex"
	pairPeer = "192.168.1.20:51000"
)

var pairStarts atomic.Int64

var pairPhoneNonce = []byte("0123456789abcdef")

func pairPin(kind string, fill byte) string {
	digest := make([]byte, 32)
	for i := range digest {
		digest[i] = fill
	}
	return kind + " SHA256:" + base64.RawStdEncoding.EncodeToString(digest)
}

var pairPins = []string{pairPin("ssh-ed25519", 1), pairPin("ecdsa-sha2-nistp256", 2)}

type pairProbe struct{}

func (pairProbe) HostKeys(context.Context) ([]string, error) { return pairPins, nil }

type pairListener struct {
	mu      sync.Mutex
	opens   int
	handler pairing.Handler
	ended   func(pairing.End)
}

func (l *pairListener) Open(_ context.Context, h pairing.Handler, ended func(pairing.End)) (int, func(), error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.opens++
	l.handler, l.ended = h, ended
	return 40000 + l.opens, func() {}, nil
}

func (l *pairListener) current() pairing.Handler {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.handler
}

type pairClock struct{}

func (pairClock) Now() time.Time { return time.Now() }

func (pairClock) AfterFunc(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, f).Stop
}

type pairRig struct {
	service  *pairing.Service
	listener *pairListener
}

func newPairRig(keys *phones.Service) *pairRig {
	listener := &pairListener{}
	return &pairRig{listener: listener, service: pairing.New(pairing.Ports{Probe: pairProbe{}, Listener: listener, Clock: pairClock{}, Random: rand.Reader}, keys, pairUser)}
}

type pairingShape struct {
	State    string `json:"state"`
	Session  string `json:"session"`
	Code     string `json:"code"`
	Port     int    `json:"port"`
	Deadline string `json:"deadline"`
	Reason   string `json:"reason"`
	Peer     string `json:"peer"`
}

func (h *harness) pairingSnapshot(t *testing.T) pairingShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-pairing", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[pairingShape](t, resp)
}

func (h *harness) pairStart(t *testing.T, key string) pairingShape {
	t.Helper()
	resp := h.command(t, key, `{"type":"phone.pair_start","payload":{}}`)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[pairingShape]](t, resp).Result
}

func (h *harness) pairConfirmed(t *testing.T) (session, code string) {
	t.Helper()
	h.pairStart(t, fmt.Sprintf("pair-start-%s-%d", t.Name(), pairStarts.Add(1)))
	key, err := domain.ParsePhoneKey(phoneKeyLine)
	require.NoError(t, err)
	handler := h.pair.listener.current()
	_, err = handler.Hello(domain.PairCommit(key, pairPhoneNonce), pairPeer)
	require.NoError(t, err)
	code, err = handler.Reveal(phoneKeyLine, pairPhoneNonce)
	require.NoError(t, err)
	handler.Confirm(true)
	snap := h.pairingSnapshot(t)
	require.Equal(t, "phoneConfirmed", snap.State)
	return snap.Session, code
}

func (h *harness) pairAllowBody(session, code string) string {
	host := h.phoneHost.Host()
	return fmt.Sprintf(`{"type":"phone.pair_allow","payload":{"session":%q,"code":%q,"port":%d,"command":%q}}`, session, code, host.Port, host.Command)
}

func TestPairing_NothingIsWrittenUntilTheOwnerAllowsAndTheCardHasTheLineAndTheNumber(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	line := r.authorizedLine(t)

	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))

	require.Equal(t, "phone.pair_allow", parked.Command)
	require.Contains(t, parked.Text, strings.TrimSuffix(line, "\n"))
	require.Contains(t, parked.Text, "Allow only if the phone shows "+domain.SpacedPairCode(code)+".")
	require.Empty(t, r.keysFile(t))

	resp := r.decide(t, "pair-decide-1", parked.ID, "allow")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, addedShape{Added: true}, decode[commandResult[addedShape]](t, resp).Result)
	require.Equal(t, line, r.keysFile(t))
	require.Equal(t, "ok", r.confirmation(t, parked.ID).Outcome)
	require.Equal(t, "done", r.pairingSnapshot(t).State)
}

func TestPairing_APayloadWithAnotherSessionOrNumberIsRefusedWithAConflictBeforeAnythingParks(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)

	other := r.errorOf(t, r.command(t, "pair-other", r.pairAllowBody("not-the-session", code)), http.StatusConflict)
	wrong := r.errorOf(t, r.command(t, "pair-wrong", r.pairAllowBody(session, "000000")), http.StatusConflict)

	require.Equal(t, pairing.ClosedBeforeDeciding, other.Error.Message)
	require.NotEmpty(t, wrong.Error.Message)
	require.Empty(t, r.confirmations(t).Open)
	require.Empty(t, r.keysFile(t))
}

func TestPairing_ACardForASessionThatEndedIsClosedAndItsAllowIsRefused(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))

	cancel := r.command(t, "pair-cancel-1", `{"type":"phone.pair_cancel","payload":{}}`)
	require.Equal(t, http.StatusOK, cancel.StatusCode)

	closed := r.confirmation(t, parked.ID)
	require.Equal(t, "closed", closed.State)
	require.Equal(t, pairing.ClosedBeforeDeciding, closed.Reason)
	refused := r.errorOf(t, r.decide(t, "pair-decide-1", parked.ID, "allow"), http.StatusConflict)
	require.Equal(t, pairing.ClosedBeforeDeciding, refused.Error.Message)
	require.Empty(t, r.keysFile(t))
	require.Empty(t, r.confirmations(t).Open)
}

func TestPairing_ACardForSessionAIsNotWrittenByTheOwnerAllowingItAfterSessionBStarted(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))
	r.pair.service.Cancel()
	again := r.pairStart(t, "pair-start-second")
	require.NotEqual(t, session, again.Session)

	refused := r.errorOf(t, r.decide(t, "pair-decide-1", parked.ID, "allow"), http.StatusConflict)

	require.Equal(t, pairing.ClosedBeforeDeciding, refused.Error.Message)
	require.Empty(t, r.keysFile(t))
}

func TestPairing_AnAlreadyAuthorizedKeyAnswersAddedFalse(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	first := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))
	require.Equal(t, http.StatusOK, r.decide(t, "pair-decide-1", first.ID, "allow").StatusCode)
	session, code = r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-2", r.pairAllowBody(session, code))

	resp := r.decide(t, "pair-decide-2", parked.ID, "allow")

	require.Equal(t, addedShape{Added: false}, decode[commandResult[addedShape]](t, resp).Result)
	require.Equal(t, r.authorizedLine(t), r.keysFile(t), "the line is there once")
}

func TestPairing_APortOrCommandThatIsNotTheEnginesOwnIsRefusedWithTheSentenceAndNothingParks(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	host := r.phoneHost.Host()
	body := func(port int, command string) string {
		return fmt.Sprintf(`{"type":"phone.pair_allow","payload":{"session":%q,"code":%q,"port":%d,"command":%q}}`, session, code, port, command)
	}

	port := r.errorOf(t, r.command(t, "pair-port", body(host.Port+1, host.Command)), http.StatusConflict)
	command := r.errorOf(t, r.command(t, "pair-command", body(host.Port, "/usr/bin/true")), http.StatusConflict)

	require.Equal(t, engineMoved, port.Error.Message)
	require.Equal(t, engineMoved, command.Error.Message)
	require.Empty(t, r.confirmations(t).Open)
	require.Empty(t, r.keysFile(t))
}

func TestPairing_AnEngineThatMovedWhileTheCardWaitedRefusesTheAllowWithTheSentenceAndTheCardFails(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))
	host := r.phoneHost.Host()
	r.phoneHost.set(phones.Host{Port: host.Port + 1, Command: host.Command})

	failed := r.errorOf(t, r.decide(t, "pair-decide-1", parked.ID, "allow"), http.StatusConflict)

	require.Equal(t, engineMoved, failed.Error.Message)
	require.Empty(t, r.keysFile(t))
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "allowed", done.State)
	require.Equal(t, "failed", done.Outcome)
	require.Equal(t, engineMoved, done.Reason)
}

func TestPairing_AFolderThatSshdWouldIgnoreRefusesTheAllowWithItsSentenceNotTheGenericOne(t *testing.T) {
	r := startConfirming(t)
	require.NoError(t, os.Mkdir(filepath.Join(r.phoneHome, ".ssh"), 0o700))
	require.NoError(t, os.Chmod(filepath.Join(r.phoneHome, ".ssh"), 0o777))
	session, code := r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))

	failed := r.errorOf(t, r.decide(t, "pair-decide-1", parked.ID, "allow"), http.StatusConflict)

	require.Equal(t, "conflict", failed.Error.Code)
	require.Contains(t, failed.Error.Message, "sshd would ignore the key")
	require.NotContains(t, failed.Error.Message, "reload and try again")
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "failed", done.Outcome)
	require.Contains(t, done.Reason, "sshd would ignore the key")
	require.Empty(t, r.keysFile(t))
}

func TestPairing_DenyWritesNothing(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)
	parked := r.park(t, "pair-allow-1", r.pairAllowBody(session, code))

	require.Equal(t, http.StatusOK, r.decide(t, "pair-deny-1", parked.ID, "deny").StatusCode)

	require.Empty(t, r.keysFile(t))
	require.Equal(t, "denied", r.confirmation(t, parked.ID).State)
}

func TestPairing_StartIsRefusedWhileOpenAndTheSnapshotShowsOnlyWhatThePageNeeds(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, "off", h.pairingSnapshot(t).State)

	started := h.pairStart(t, "pair-start-1")
	again := h.errorOf(t, h.command(t, "pair-start-2", `{"type":"phone.pair_start","payload":{}}`), http.StatusConflict)

	require.Equal(t, "listening", started.State)
	require.Equal(t, 40001, started.Port)
	require.NotEmpty(t, started.Session)
	require.Equal(t, pairing.AlreadyOpen, again.Error.Message)
	raw := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-pairing", "", nil)
	body := decode[map[string]any](t, raw)
	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	require.ElementsMatch(t, []string{"state", "session", "code", "port", "deadline", "reason", "peer"}, keys)
}

func TestPairing_TheSnapshotNeverCarriesKeyOrNonceMaterial(t *testing.T) {
	r := startConfirming(t)
	session, code := r.pairConfirmed(t)

	resp := r.do(t, http.MethodGet, "/api/v1/snapshot/phone-pairing", "", nil)
	var text strings.Builder
	for k, v := range decode[map[string]any](t, resp) {
		fmt.Fprint(&text, k, "=", v, ";")
	}

	require.Contains(t, text.String(), code)
	require.Contains(t, text.String(), session)
	require.NotContains(t, text.String(), phoneBlob)
	require.NotContains(t, text.String(), string(pairPhoneNonce))
	require.NotContains(t, text.String(), "SHA256:")
}

func TestPairing_OnlyTheSignedInOwnerReachesTheThreeCommandsAndTheSnapshot(t *testing.T) {
	h := start(t)
	bodies := []string{
		`{"type":"phone.pair_start","payload":{}}`,
		`{"type":"phone.pair_cancel","payload":{}}`,
		h.pairAllowBody("s", "123456"),
	}

	for i, body := range bodies {
		require.Equal(t, http.StatusUnauthorized, h.command(t, fmt.Sprintf("pair-anon-%d", i), body).StatusCode, body)
	}
	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/phone-pairing", "", nil).StatusCode)
	h.login(t)
	for i, body := range bodies {
		noOrigin := h.do(t, http.MethodPost, "/api/v1/commands", body, map[string]string{"X-SCV-Client": "1", "Idempotency-Key": fmt.Sprintf("pair-no-origin-%d", i), "Content-Type": "application/json"})
		require.Equal(t, http.StatusForbidden, noOrigin.StatusCode, body)
	}
	require.Equal(t, "off", h.pairingSnapshot(t).State)
}

func TestPairing_TheHelloNamesTheCommandsAndTheSnapshot(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	for _, name := range []string{"phone.pair_start", "phone.pair_cancel", "phone.pair_allow", "snapshot.phone_pairing"} {
		require.Contains(t, hello.Capabilities, name)
	}
}
