package httpapi_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

type pullWatchPrefs struct{ settings pullwatch.Settings }

func (p *pullWatchPrefs) Load(context.Context) (pullwatch.Settings, bool, error) {
	return p.settings, true, nil
}

func (p *pullWatchPrefs) Save(_ context.Context, s pullwatch.Settings) error {
	p.settings = s
	return nil
}

type scriptedPulls struct {
	mu    sync.Mutex
	looks [][]domain.PullSight
	calls int
}

func (s *scriptedPulls) Observe(context.Context) (pullwatch.Observation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	if len(s.looks) == 0 {
		return pullwatch.Observation{Login: "zhad"}, nil
	}
	return pullwatch.Observation{Login: "zhad", Pulls: s.looks[min(s.calls, len(s.looks))-1]}, nil
}

type silentHost struct{}

func (silentHost) Tell(context.Context, string) (bool, error) { return true, nil }

type stillClock struct{}

func (stillClock) Now() time.Time                       { return time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC) }
func (stillClock) After(time.Duration) <-chan time.Time { return nil }

func pullWatchForTests(pulls *scriptedPulls) *pullwatch.Service {
	return pullwatch.New(&pullWatchPrefs{}, pulls, silentHost{}, stillClock{})
}

type githubStatus struct {
	Watch       bool   `json:"watch"`
	HostActs    bool   `json:"host_acts"`
	PersonasAct bool   `json:"personas_act"`
	Failure     string `json:"failure"`
	Events      []any  `json:"events"`
}

func (h *harness) githubSnapshot(t *testing.T) githubStatus {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/github", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[githubStatus](t, resp)
}

func TestGithub_TheOwnersChoicesAreKeptAndShownInTheSnapshot(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Equal(t, githubStatus{Events: []any{}}, h.githubSnapshot(t))

	resp := h.command(t, "gh-1", `{"type":"github.set","payload":{"watch":true,"host_acts":false,"personas_act":true}}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, githubStatus{Watch: true, PersonasAct: true, Events: []any{}}, h.githubSnapshot(t))
}

func TestGithub_EveryChoiceMustBeSent(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "gh-2", `{"type":"github.set","payload":{"watch":true}}`)

	require.Equal(t, http.StatusBadRequest, resp.StatusCode)
	require.False(t, h.githubSnapshot(t).Watch)
}

func TestGithub_ItNeedsTheOwnersSession(t *testing.T) {
	h := start(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/github", "", nil)

	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
