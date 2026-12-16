package httpapi_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const (
	phoneBlob    = "AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEPGh9H9fhA37NaHq5yFzjMhA6dYWmevWIT/D2oL1Xjz+YYREQ0xmDF3YT4gZ2LNaWgquYYea8jrM4l6b0BrSS4="
	phoneKeyLine = "ecdsa-sha2-nistp256 " + phoneBlob + " alex-phone"
	phoneCommand = "/usr/bin/env '/Applications/Silly-Cone Valley.app/Contents/MacOS/scvd' open"
	engineMoved  = "The engine's address changed, nothing was written."
)

type phoneHostStub struct{ host atomic.Pointer[phones.Host] }

func (s *phoneHostStub) Host() phones.Host {
	if host := s.host.Load(); host != nil {
		return *host
	}
	return phones.Host{}
}

func (s *phoneHostStub) set(host phones.Host) { s.host.Store(&host) }

type phoneHostShape struct {
	Port    int    `json:"port"`
	Command string `json:"command"`
}

type addedShape struct {
	Added bool `json:"added"`
}

func (h *harness) phoneBody(port int, command string) string {
	return fmt.Sprintf(`{"type":"phone.authorize_key","payload":{"public_key":%q,"port":%d,"command":%q}}`, phoneKeyLine, port, command)
}

func (h *harness) ownBody() string {
	host := h.phoneHost.Host()
	return h.phoneBody(host.Port, host.Command)
}

func (h *harness) authorizedLine(t *testing.T) string {
	t.Helper()
	key, err := domain.ParsePhoneKey(phoneKeyLine)
	require.NoError(t, err)
	host := h.phoneHost.Host()
	line, err := domain.AuthorizedLine(key, host.Port, host.Command)
	require.NoError(t, err)
	return line
}

func (h *harness) keysFile(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(h.phoneHome, ".ssh", "authorized_keys"))
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(data)
}

func (h *harness) errorOf(t *testing.T, resp *http.Response, status int) failure {
	t.Helper()
	require.Equal(t, status, resp.StatusCode)
	return decode[failure](t, resp)
}

func TestPhones_NothingIsWrittenUntilTheOwnerAllowsAndTheCardShowsTheExactLine(t *testing.T) {
	r := startConfirming(t)
	line := r.authorizedLine(t)

	parked := r.park(t, "phone-1", r.ownBody())

	require.Equal(t, "phone.authorize_key", parked.Command)
	require.Equal(t, "open", parked.State)
	require.Contains(t, parked.Text, strings.TrimSuffix(line, "\n"))
	require.Empty(t, r.keysFile(t), "nothing is written while the confirmation waits")
	require.Equal(t, []confirmationShape{parked}, r.confirmations(t).Open)

	resp := r.decide(t, "phone-allow-1", parked.ID, "allow")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, addedShape{Added: true}, decode[commandResult[addedShape]](t, resp).Result)
	require.Equal(t, line, r.keysFile(t))
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "allowed", done.State)
	require.Equal(t, "ok", done.Outcome)
}

func TestPhones_ARetryUnderTheSameKeyAfterTheAllowGetsTheRecordedResultAndWritesNothingMore(t *testing.T) {
	r := startConfirming(t)
	body := r.ownBody()
	parked := r.park(t, "phone-1", body)
	require.Equal(t, http.StatusOK, r.decide(t, "phone-allow-1", parked.ID, "allow").StatusCode)
	written := r.keysFile(t)

	replay := r.command(t, "phone-1", body)

	require.Equal(t, http.StatusOK, replay.StatusCode)
	require.Equal(t, "true", replay.Header.Get("Idempotent-Replayed"))
	require.Equal(t, addedShape{Added: true}, decode[commandResult[addedShape]](t, replay).Result)
	require.Equal(t, written, r.keysFile(t))
}

func TestPhones_TheSameKeyAskedAgainUnderANewIdempotencyKeyAnswersAddedFalse(t *testing.T) {
	r := startConfirming(t)
	body := r.ownBody()
	first := r.park(t, "phone-1", body)
	require.Equal(t, http.StatusOK, r.decide(t, "phone-allow-1", first.ID, "allow").StatusCode)
	written := r.keysFile(t)

	again := r.park(t, "phone-2", body)
	resp := r.decide(t, "phone-allow-2", again.ID, "allow")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, addedShape{Added: false}, decode[commandResult[addedShape]](t, resp).Result)
	require.Equal(t, written, r.keysFile(t), "the line is there once")
}

func TestPhones_ABadKeyIsRefusedBeforeAnythingParks(t *testing.T) {
	r := startConfirming(t)
	host := r.phoneHost.Host()

	for _, key := range []string{"", "not a key", "ssh-rsa AAAAB3NzaC1yc2E bad", phoneKeyLine + "\nssh-ed25519 AAAA other"} {
		body := fmt.Sprintf(`{"type":"phone.authorize_key","payload":{"public_key":%q,"port":%d,"command":%q}}`, key, host.Port, host.Command)

		resp := r.command(t, "phone-bad", body)

		require.Equal(t, "invalid", r.code(t, resp, http.StatusBadRequest), key)
	}

	require.Empty(t, r.confirmations(t).Open)
	require.Empty(t, r.keysFile(t))
}

func TestPhones_APayloadThatDoesNotMatchTheCommandIsRefusedBeforeAnythingParks(t *testing.T) {
	r := startConfirming(t)

	resp := r.command(t, "phone-bad", `{"type":"phone.authorize_key","payload":{"public_key":"x","port":1,"command":"/x","extra":true}}`)

	require.Equal(t, "invalid", r.code(t, resp, http.StatusBadRequest))
	require.Empty(t, r.confirmations(t).Open)
}

func TestPhones_APortOrCommandThatIsNotTheEnginesOwnIsRefusedWithTheSentenceAndNothingParks(t *testing.T) {
	r := startConfirming(t)
	host := r.phoneHost.Host()

	port := r.errorOf(t, r.command(t, "phone-port", r.phoneBody(host.Port+1, host.Command)), http.StatusConflict)
	command := r.errorOf(t, r.command(t, "phone-command", r.phoneBody(host.Port, "/usr/bin/true")), http.StatusConflict)

	require.Equal(t, engineMoved, port.Error.Message)
	require.Equal(t, engineMoved, command.Error.Message)
	require.Empty(t, r.confirmations(t).Open)
	require.Empty(t, r.keysFile(t))
}

func TestPhones_AnEngineThatMovedWhileTheCardWaitedRefusesTheAllowWithTheSentenceAndTheCardFails(t *testing.T) {
	r := startConfirming(t)
	parked := r.park(t, "phone-1", r.ownBody())
	host := r.phoneHost.Host()
	r.phoneHost.set(phones.Host{Port: host.Port + 1, Command: host.Command})

	failed := r.errorOf(t, r.decide(t, "phone-allow-1", parked.ID, "allow"), http.StatusConflict)

	require.Equal(t, engineMoved, failed.Error.Message)
	require.Empty(t, r.keysFile(t))
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "allowed", done.State)
	require.Equal(t, "failed", done.Outcome)
	require.Equal(t, engineMoved, done.Reason)
}

func TestPhones_AFolderThatSshdWouldIgnoreRefusesTheAllowWithItsSentenceNotTheGenericOne(t *testing.T) {
	r := startConfirming(t)
	require.NoError(t, os.Mkdir(filepath.Join(r.phoneHome, ".ssh"), 0o700))
	require.NoError(t, os.Chmod(filepath.Join(r.phoneHome, ".ssh"), 0o777))
	parked := r.park(t, "phone-1", r.ownBody())

	failed := r.errorOf(t, r.decide(t, "phone-allow-1", parked.ID, "allow"), http.StatusConflict)

	require.Equal(t, "conflict", failed.Error.Code)
	require.Contains(t, failed.Error.Message, "sshd would ignore the key")
	require.NotContains(t, failed.Error.Message, "reload and try again")
	done := r.confirmation(t, parked.ID)
	require.Equal(t, "failed", done.Outcome)
	require.Contains(t, done.Reason, "sshd would ignore the key")
	require.Empty(t, r.keysFile(t))
}

func TestPhones_DenyWritesNothing(t *testing.T) {
	r := startConfirming(t)
	parked := r.park(t, "phone-1", r.ownBody())

	require.Equal(t, http.StatusOK, r.decide(t, "phone-deny-1", parked.ID, "deny").StatusCode)

	require.Empty(t, r.keysFile(t))
	require.Equal(t, "denied", r.confirmation(t, parked.ID).State)
}

func TestPhones_TheHostSnapshotAnswersTheEnginesOwnPortAndCommand(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-host", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[phoneHostShape](t, resp)
	require.Equal(t, phoneHostShape{Port: h.phoneHost.Host().Port, Command: phoneCommand}, got)
	require.Contains(t, h.base, fmt.Sprintf(":%d", got.Port))
}

func TestPhones_OnlyTheSignedInOwnerReachesTheCommandAndTheSnapshot(t *testing.T) {
	h := start(t)

	command := h.command(t, "phone-anon", h.ownBody())
	snapshot := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-host", "", nil)
	h.login(t)
	noOrigin := h.do(t, http.MethodPost, "/api/v1/commands", h.ownBody(), map[string]string{"X-SCV-Client": "1", "Idempotency-Key": "phone-no-origin", "Content-Type": "application/json"})
	foreign := h.do(t, http.MethodPost, "/api/v1/commands", h.ownBody(), map[string]string{"Origin": "http://evil.example", "X-SCV-Client": "1", "Idempotency-Key": "phone-foreign", "Content-Type": "application/json"})

	require.Equal(t, http.StatusUnauthorized, command.StatusCode)
	require.Equal(t, http.StatusUnauthorized, snapshot.StatusCode)
	require.Equal(t, http.StatusForbidden, noOrigin.StatusCode)
	require.Equal(t, http.StatusForbidden, foreign.StatusCode)
	require.Empty(t, h.keysFile(t))
}

func TestPhones_TheHelloNamesTheCommandAndTheSnapshot(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, hello.Capabilities, "phone.authorize_key")
	require.Contains(t, hello.Capabilities, "snapshot.phone_host")
}
