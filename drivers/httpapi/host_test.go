package httpapi_test

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
)

func TestShutdown_ADialedConnectionThatNeverSpeaksDoesNotHoldTheEngine(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- httpapi.Serve(ctx, ln, httpapi.Options{
			UI: fstest.MapFS{"index.html": {Data: []byte("ui")}}, Token: launchToken, Logger: slog.New(slog.DiscardHandler),
		})
	}()
	silent, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	defer silent.Close()
	resp, err := http.Get("http://" + ln.Addr().String() + "/")
	require.NoError(t, err)
	resp.Body.Close()
	started := time.Now()

	cancel()

	select {
	case err := <-done:
		require.NoError(t, err)
		require.Less(t, time.Since(started), 2*time.Second, "closing a socket that never spoke is not work to wait for")
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return")
	}
}

func TestHost_OnlyTheEnginesOwnLoopbackAddressIsServed(t *testing.T) {
	h := start(t)
	h.login(t)
	u, err := url.Parse(h.base)
	require.NoError(t, err)
	port := u.Port()
	command := `{"type":"persona.rename","payload":{"persona_id":"richard","name":"R"}}`
	paths := []struct {
		method, path, body string
	}{
		{http.MethodGet, "/api/v1/hello", ""},
		{http.MethodGet, "/api/v1/snapshot/roster", ""},
		{http.MethodGet, "/", ""},
		{http.MethodPost, "/auth/session", `{"token":"` + launchToken + `"}`},
		{http.MethodPost, "/api/v1/commands", command},
	}
	foreign := []string{
		"evil.example",
		"evil.example:" + port,
		"127.0.0.1",
		"127.0.0.1:" + otherPort(port),
		"localhost",
		"localhost:" + port,
		"localhost:" + otherPort(port),
		"127.0.0.1.evil.example:" + port,
		"localhost.evil.example:" + port,
		"[::1]:" + port,
		"0.0.0.0:" + port,
		"127.0.0.1:" + port + ".evil.example",
	}
	for _, host := range foreign {
		for _, p := range paths {
			req, err := http.NewRequestWithContext(t.Context(), p.method, h.base+p.path, strings.NewReader(p.body))
			require.NoError(t, err)
			req.Host = host
			req.Header.Set("Origin", h.origin)
			req.Header.Set("X-SCV-Client", "1")
			req.Header.Set("Idempotency-Key", "host-guard")
			req.Header.Set("Content-Type", "application/json")

			resp, err := h.client.Do(req)
			require.NoError(t, err)
			resp.Body.Close()

			require.Equal(t, http.StatusForbidden, resp.StatusCode, "%s %s with Host %q", p.method, p.path, host)
		}
	}
}

func TestHost_TheEnginesOwnLoopbackAddressIsServed(t *testing.T) {
	h := start(t)
	u, err := url.Parse(h.base)
	require.NoError(t, err)
	for _, host := range []string{net.JoinHostPort("127.0.0.1", u.Port())} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, h.base+"/api/v1/hello", nil)
		require.NoError(t, err)
		req.Host = host

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode, host)
	}
}

func TestOrigin_ALocalhostOriginIsRefusedForACommand(t *testing.T) {
	h := start(t)
	h.login(t)
	u, err := url.Parse(h.base)
	require.NoError(t, err)

	resp := h.do(t, http.MethodPost, "/api/v1/commands", `{"type":"persona.rename","payload":{"persona_id":"richard","name":"R"}}`, map[string]string{
		"Origin": "http://localhost:" + u.Port(), "X-SCV-Client": "1", "Idempotency-Key": "localhost-origin", "Content-Type": "application/json",
	})

	require.Equal(t, http.StatusForbidden, resp.StatusCode)
}

func otherPort(port string) string {
	if port == "9" {
		return "10"
	}
	return "9"
}
