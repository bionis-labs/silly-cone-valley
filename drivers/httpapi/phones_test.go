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

func TestPhones_TheHostSnapshotAnswersTheEnginesOwnPortAndCommand(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-host", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[phoneHostShape](t, resp)
	require.Equal(t, phoneHostShape{Port: h.phoneHost.Host().Port, Command: phoneCommand}, got)
	require.Contains(t, h.base, fmt.Sprintf(":%d", got.Port))
}

func TestPhones_OnlyTheSignedInOwnerReachesTheSnapshot(t *testing.T) {
	h := start(t)

	anonymous := h.do(t, http.MethodGet, "/api/v1/snapshot/phone-host", "", nil)

	require.Equal(t, http.StatusUnauthorized, anonymous.StatusCode)
}

func TestPhones_TheHelloNamesTheSnapshot(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, hello.Capabilities, "snapshot.phone_host")
}

type pairedPhonesShape struct {
	Phones []struct {
		Fingerprint string `json:"fingerprint"`
		Comment     string `json:"comment"`
	} `json:"phones"`
}

type removedShape struct {
	Removed int `json:"removed"`
}

const ownersKey = "ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQCowner alex@laptop\n"

func (h *harness) seedKeys(t *testing.T, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(h.phoneHome, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(h.phoneHome, ".ssh", "authorized_keys"), []byte(content), 0o600))
}

func (h *harness) pairedPhones(t *testing.T) pairedPhonesShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/phones", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[pairedPhonesShape](t, resp)
}

func removeBody(fingerprint string) string {
	return fmt.Sprintf(`{"type":"phone.remove","payload":{"fingerprint":%q}}`, fingerprint)
}

func TestPhones_ThePairedListHasTheEnginesOwnLinesAndNeverTheOwnersKeys(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedKeys(t, ownersKey+h.authorizedLine(t))

	got := h.pairedPhones(t)

	require.Len(t, got.Phones, 1)
	require.Equal(t, "alex-phone", got.Phones[0].Comment)
	require.Regexp(t, `^SHA256:[A-Za-z0-9+/]{43}$`, got.Phones[0].Fingerprint)
}

func TestPhones_NoKeyFileIsAnEmptyListAndNothingIsCreated(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Empty(t, h.pairedPhones(t).Phones)
	_, err := os.Stat(filepath.Join(h.phoneHome, ".ssh"))
	require.True(t, os.IsNotExist(err))
}

func TestPhones_OnlyTheSignedInOwnerReachesThePairedList(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/phones", "", nil).StatusCode)
}

func TestPhones_RemovingAPhoneWaitsForTheOwnerAndTheCardShowsTheExactLine(t *testing.T) {
	r := startConfirming(t)
	line := r.authorizedLine(t)
	r.seedKeys(t, ownersKey+line)
	fingerprint := r.pairedPhones(t).Phones[0].Fingerprint

	parked := r.park(t, "remove-1", removeBody(fingerprint))

	require.Equal(t, "phone.remove", parked.Command)
	require.Contains(t, parked.Text, strings.TrimSuffix(line, "\n"))
	require.Equal(t, ownersKey+line, r.keysFile(t))

	resp := r.decide(t, "remove-decide-1", parked.ID, "allow")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, removedShape{Removed: 1}, decode[commandResult[removedShape]](t, resp).Result)
	require.Equal(t, ownersKey, r.keysFile(t))
	require.Empty(t, r.pairedPhones(t).Phones)
}

func TestPhones_DenyingTheCardRemovesNothing(t *testing.T) {
	r := startConfirming(t)
	line := r.authorizedLine(t)
	r.seedKeys(t, line)
	parked := r.park(t, "remove-1", removeBody(r.pairedPhones(t).Phones[0].Fingerprint))

	resp := r.decide(t, "remove-decide-1", parked.ID, "deny")

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, line, r.keysFile(t))
}

func TestPhones_RemovingAKeyNobodyPairedIsRefusedBeforeAnythingParks(t *testing.T) {
	r := startConfirming(t)
	r.seedKeys(t, ownersKey+r.authorizedLine(t))

	failed := r.errorOf(t, r.command(t, "remove-nobody", removeBody("SHA256:nobody")), http.StatusConflict)

	require.Equal(t, "No paired phone has that key.", failed.Error.Message)
	require.Empty(t, r.confirmations(t).Open)
}

func TestPhones_ThePhoneRemovalNamesAreInTheHello(t *testing.T) {
	h := start(t)
	hello := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	for _, name := range []string{"phone.remove", "snapshot.phones"} {
		require.Contains(t, hello.Capabilities, name)
	}
}
