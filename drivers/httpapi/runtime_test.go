package httpapi_test

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type stubInspector struct {
	mu    sync.Mutex
	probe domain.RuntimeProbe
	calls int
}

func (s *stubInspector) Inspect(context.Context) domain.RuntimeProbe {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.probe
}

func (s *stubInspector) set(p domain.RuntimeProbe) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.probe = p
}

func (s *stubInspector) looked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

type claudeShape struct {
	State   string `json:"state"`
	Blocked bool   `json:"blocked"`
	Found   string `json:"found"`
	Minimum string `json:"minimum"`
	Tested  string `json:"tested"`
	Path    string `json:"path"`
	Printed string `json:"printed"`
}

type deskWithClaude struct {
	Runtimes struct {
		Claude claudeShape `json:"claude"`
	} `json:"runtimes"`
}

func (h *harness) claudeOnDesk(t *testing.T) claudeShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[deskWithClaude](t, resp).Runtimes.Claude
}

func TestClaude_TheDeskSaysWhatTheLastCheckFound(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, claudeShape{State: "ok", Blocked: false, Found: "2.1.332", Minimum: "2.1.332", Tested: "2.1.335", Path: "/usr/bin/claude"}, h.claudeOnDesk(t))
}

func TestClaude_EveryStateIsOnTheDeskWithItsFacts(t *testing.T) {
	for name, c := range map[string]struct {
		probe domain.RuntimeProbe
		want  claudeShape
	}{
		"newer minor": {domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "2.2.0", SignIn: domain.SignedIn}, claudeShape{"ok_newer_minor", false, "2.2.0", "2.1.332", "2.1.335", "/usr/bin/claude", ""}},
		"missing":     {domain.RuntimeProbe{Binary: "/usr/bin/claude", Missing: true}, claudeShape{"missing", true, "", "2.1.332", "2.1.335", "/usr/bin/claude", ""}},
		"too old":     {domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "2.1.331"}, claudeShape{"too_old", true, "2.1.331", "2.1.332", "2.1.335", "/usr/bin/claude", ""}},
		"unreadable":  {domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "?"}, claudeShape{"unknown_version", true, "", "2.1.332", "2.1.335", "/usr/bin/claude", "?"}},
		"signed out":  {domain.RuntimeProbe{Binary: "/usr/bin/claude", VersionOutput: "2.1.332", SignIn: domain.SignedOut}, claudeShape{"not_signed_in", true, "2.1.332", "2.1.332", "2.1.335", "/usr/bin/claude", ""}},
	} {
		h := start(t)
		h.login(t)
		h.probe.set(c.probe)
		h.claude.Check(t.Context())

		require.Equal(t, c.want, h.claudeOnDesk(t), name)
	}
}

func TestClaude_TheCheckCommandLooksAgainAndAnswersWithTheNewResult(t *testing.T) {
	h := start(t)
	h.login(t)
	h.probe.set(domain.RuntimeProbe{Missing: true})
	h.claude.Check(t.Context())
	before := h.probe.looked()
	require.True(t, h.claudeOnDesk(t).Blocked)

	h.probe.set(domain.RuntimeProbe{VersionOutput: "2.1.332", SignIn: domain.SignedIn})
	resp := h.send(t, "runtime.check", `{}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[claudeShape]](t, resp)
	require.True(t, got.Accepted)
	require.Equal(t, "ok", got.Result.State)
	require.False(t, got.Result.Blocked)
	require.Equal(t, before+1, h.probe.looked())
	require.Equal(t, "ok", h.claudeOnDesk(t).State)
}

func TestClaude_TheCheckCommandRefusesAPayloadItDoesNotKnow(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.send(t, "runtime.check", `{"force":true}`)

	require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest))
}

func TestClaude_TheCheckIsAdvertisedAsACapability(t *testing.T) {
	h := start(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, got["capabilities"], "runtime.check")
}

func TestClaude_ARunResumeRefusedByTheCheckAnswersWithItsOwnCodeAndTheReason(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedInterruptedRun(t, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "erlich")
	h.probe.set(domain.RuntimeProbe{VersionOutput: "2.1.332", SignIn: domain.SignedOut})
	h.claude.Check(t.Context())

	resp := h.send(t, "run.resume", `{"run_id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"}`)

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	got := decode[failure](t, resp)
	require.Equal(t, "runtime_unusable", got.Error.Code)
	require.Contains(t, got.Error.Message, "Claude Code is not signed in")
	runs := h.desk(t).Runs
	require.Len(t, runs, 1)
	require.Equal(t, "interrupted", runs[0].State)
}
