package enginehttp_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/enginehttp"
)

type fakeEngine struct {
	mu       sync.Mutex
	server   *httptest.Server
	tokens   []string
	forgot   bool
	snapshot string
	stream   func(w http.ResponseWriter, r *http.Request)
	hold     chan struct{}
}

func newEngine(t *testing.T) *fakeEngine {
	e := &fakeEngine{snapshot: `{"value":7}`, hold: make(chan struct{})}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /auth/session", func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 256)
		n, _ := r.Body.Read(body)
		e.mu.Lock()
		e.tokens = append(e.tokens, string(body[:n]))
		e.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: "scv_s", Value: "s1", Path: "/"})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/v1/snapshot/value", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		forgot, text := e.forgot, e.snapshot
		e.mu.Unlock()
		if forgot {
			http.Error(w, "no session", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(text))
	})
	mux.HandleFunc("GET /api/v1/snapshot/slow", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-e.hold:
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("GET /api/v1/snapshot/notify", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"disabled":["plan","nonsense"],"quiet":"22:00-07:00"}`))
	})
	mux.HandleFunc("GET /api/v1/events", func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		stream := e.stream
		e.mu.Unlock()
		stream(w, r)
	})
	e.server = httptest.NewServer(mux)
	t.Cleanup(e.server.Close)
	t.Cleanup(func() { close(e.hold) })
	return e
}

func (e *fakeEngine) address() string { return e.server.URL + "/#t=launch-token" }

func TestDial_OnlyAnAddressOnThisComputerWithAPlainPortAndATokenIsDialled(t *testing.T) {
	refused := []struct{ name, address, because string }{
		{"a name", "http://localhost:8080/#t=x", "not one on this computer"},
		{"another host", "http://example.com:8080/#t=x", "not one on this computer"},
		{"another loopback address", "http://127.0.0.2:8080/#t=x", "not one on this computer"},
		{"https", "https://127.0.0.1:8080/#t=x", "not one on this computer"},
		{"user info naming another host", "http://127.0.0.1@example.com:8080/#t=x", "not one on this computer"},
		{"not an address", "::::", "not one on this computer"},
		{"no port", "http://127.0.0.1/#t=x", "no plain port"},
		{"port zero", "http://127.0.0.1:0/#t=x", "no plain port"},
		{"a padded port", "http://127.0.0.1:08080/#t=x", "no plain port"},
		{"a port too large", "http://127.0.0.1:70000/#t=x", "no plain port"},
		{"no token", "http://127.0.0.1:8080/", "no launch token"},
		{"an empty token", "http://127.0.0.1:8080/#t=", "no launch token"},
	}
	for _, c := range refused {
		_, err := enginehttp.Dial(t.Context(), c.address)

		require.ErrorContains(t, err, c.because, c.name)
	}
}

func TestDial_AnotherNameForThisComputerIsNeverContactedAndTheTokenNeverLeavesIt(t *testing.T) {
	e := newEngine(t)
	named := strings.Replace(e.address(), "127.0.0.1", "localhost", 1)

	_, err := enginehttp.Dial(t.Context(), named)

	require.ErrorContains(t, err, "not one on this computer")
	e.mu.Lock()
	defer e.mu.Unlock()
	require.Empty(t, e.tokens, "no session request reached the engine")
}

func TestDial_TheOriginIsComputedFromTheAddressItDialledAndTheTokenGoesToTheSessionOnly(t *testing.T) {
	e := newEngine(t)

	c, err := enginehttp.Dial(t.Context(), e.address())

	require.NoError(t, err)
	host := strings.TrimPrefix(e.server.URL, "http://")
	require.Equal(t, "http://"+host, c.Base)
	require.Equal(t, host, c.Origin)
	require.Equal(t, enginehttp.RequestTimeout, c.Timeout)
	require.Len(t, e.tokens, 1)
	require.Contains(t, e.tokens[0], "launch-token")
	require.NotContains(t, c.Base+c.Origin, "launch-token")
}

func TestDial_AnEngineThatRefusesTheSessionIsAnErrorWithoutTheToken(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", http.StatusForbidden) }))
	t.Cleanup(refusing.Close)

	_, err := enginehttp.Dial(t.Context(), refusing.URL+"/#t=launch-token")

	require.ErrorContains(t, err, "refused a session")
	require.NotContains(t, err.Error(), "launch-token")
}

func TestGet_ReadsASnapshotAndTellsAForgottenSessionFromAnyOtherFailure(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)
	var got struct {
		Value int `json:"value"`
	}

	require.NoError(t, c.Get(t.Context(), "/api/v1/snapshot/value", &got))
	require.Equal(t, 7, got.Value)
	missing := c.Get(t.Context(), "/api/v1/snapshot/missing", &got)
	var refused *enginehttp.StatusError
	require.ErrorAs(t, missing, &refused)
	require.Equal(t, http.StatusNotFound, refused.Code)
	require.Equal(t, "/api/v1/snapshot/missing", refused.Path)
	require.ErrorContains(t, missing, "404")
	e.mu.Lock()
	e.forgot = true
	e.mu.Unlock()
	require.ErrorIs(t, c.Get(t.Context(), "/api/v1/snapshot/value", &got), enginehttp.ErrUnauthenticated)
}

func TestGet_ASnapshotPastTheSizeCapIsCutAndFailsToDecode(t *testing.T) {
	e := newEngine(t)
	e.snapshot = `{"value":7,"pad":"` + strings.Repeat("x", enginehttp.MaxSnapshotBytes) + `"}`
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)

	err = c.Get(t.Context(), "/api/v1/snapshot/value", &struct{}{})

	require.Error(t, err)
}

func TestGet_ASnapshotThatNeverAnswersIsCutAtTheRequestTimeout(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)
	require.Equal(t, 15*time.Second, c.Timeout)
	c.Timeout = 50 * time.Millisecond
	done := make(chan error, 1)

	go func() { done <- c.Get(t.Context(), "/api/v1/snapshot/slow", &struct{}{}) }()

	select {
	case err := <-done:
		require.ErrorContains(t, err, "deadline exceeded")
	case <-time.After(10 * time.Second):
		t.Fatal("the read waited past its timeout")
	}
}

func TestPrefs_KeepsTheKindsThisShellKnowsAndTheQuietHours(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)

	prefs, err := c.Prefs(t.Context())

	require.NoError(t, err)
	require.False(t, prefs.Wants("plan"))
	require.True(t, prefs.Wants("approval"))
	require.Equal(t, "22:00-07:00", prefs.Quiet().String())
}

func TestStream_HandsEveryLineToTheCallerAndEndsOnResyncOrAForgottenSession(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)
	e.stream = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "id: 8\nevent: goal.proposed\ndata: {}\n\nevent: resync\ndata: {}\n\n")
	}
	var lines []string

	err = c.Stream(t.Context(), 7, func(line string) { lines = append(lines, line) })

	require.ErrorIs(t, err, enginehttp.ErrResync)
	require.Equal(t, []string{"id: 8", "event: goal.proposed", "data: {}", ""}, lines)

	e.stream = func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no session", http.StatusUnauthorized) }
	require.ErrorIs(t, c.Stream(t.Context(), 0, func(string) {}), enginehttp.ErrUnauthenticated)
}

func TestStream_AStreamThatEndsOnItsOwnIsAnUnexpectedEndAndACancelIsTheCancel(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)
	e.stream = func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, "id: 1\n\n") }

	err = c.Stream(t.Context(), 0, func(string) {})
	require.ErrorContains(t, err, "unexpected EOF")

	ctx, cancel := context.WithCancel(t.Context())
	e.stream = func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	}
	require.ErrorIs(t, c.Stream(ctx, 0, func(string) {}), context.Canceled)
}

func TestStream_ALineOverTheLimitEndsTheStreamWithAnError(t *testing.T) {
	e := newEngine(t)
	c, err := enginehttp.Dial(t.Context(), e.address())
	require.NoError(t, err)
	e.stream = func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, "data: "+strings.Repeat("x", enginehttp.MaxLineBytes+10)+"\n")
	}

	err = c.Stream(t.Context(), 0, func(string) {})

	require.ErrorContains(t, err, "read the event stream")
}
