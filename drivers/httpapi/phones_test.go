package httpapi_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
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
