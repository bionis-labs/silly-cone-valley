package httpapi_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/notifyprefs"
)

type prefsMemory struct {
	mu    sync.Mutex
	prefs domain.NotifyPrefs
	saved bool
}

func (m *prefsMemory) Load(context.Context) (domain.NotifyPrefs, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prefs, m.saved, nil
}

func (m *prefsMemory) Save(_ context.Context, prefs domain.NotifyPrefs) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prefs, m.saved = prefs, true
	return nil
}

func notifyPrefsForTests() *notifyprefs.Service {
	standupQuiet, _ := domain.NewNotifyPrefs(nil, "23:00-06:30")
	return notifyprefs.New(&prefsMemory{}, standupQuiet)
}

type notifySnapshot struct {
	Kinds    []string `json:"kinds"`
	Disabled []string `json:"disabled"`
	Quiet    string   `json:"quiet"`
}

func (h *harness) notifySnapshot(t *testing.T) notifySnapshot {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/notify", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	return decode[notifySnapshot](t, resp)
}

func TestNotify_TheDefaultsAreAllKindsOnAndTheQuietHoursOfTheStandup(t *testing.T) {
	h := start(t)
	h.login(t)

	got := h.notifySnapshot(t)

	require.Equal(t, []string{"approval", "ask", "plan", "ship", "task", "room", "hire", "lane", "github", "done", "brief", "suggestion", "note"}, got.Kinds)
	require.Empty(t, got.Disabled)
	require.Equal(t, "23:00-06:30", got.Quiet)
}

func TestNotify_ASavedChoiceIsReadBackAndReplacesTheDefault(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "notify-1", `{"type":"notify.set","payload":{"disabled":["hire","plan"],"quiet":""}}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := h.notifySnapshot(t)
	require.Equal(t, []string{"hire", "plan"}, got.Disabled)
	require.Empty(t, got.Quiet, "the owner turned the quiet hours off, so the standup's do not come back")
}

func TestNotify_ARefusedChoiceChangesNothing(t *testing.T) {
	h := start(t)
	h.login(t)

	for key, body := range map[string]string{
		"notify-sound": `{"type":"notify.set","payload":{"disabled":["sound"],"quiet":""}}`,
		"notify-time":  `{"type":"notify.set","payload":{"disabled":[],"quiet":"25:00-07:00"}}`,
		"notify-same":  `{"type":"notify.set","payload":{"disabled":[],"quiet":"07:00-07:00"}}`,
		"notify-extra": `{"type":"notify.set","payload":{"disabled":[],"quiet":"","sound":true}}`,
	} {
		require.Equal(t, "invalid", h.code(t, h.command(t, key, body), http.StatusBadRequest), key)
	}
	require.Equal(t, "23:00-06:30", h.notifySnapshot(t).Quiet)
}

func TestNotify_ARefusedPayloadShapeNamesEveryKindThereIs(t *testing.T) {
	h := start(t)
	h.login(t)

	_, message, _ := h.refusal(t, "notify.set", `{"sound":true}`, http.StatusBadRequest)

	for _, kind := range domain.NeedKinds {
		require.Regexp(t, `[\["|]`+string(kind)+`[|"\]]`, message)
	}
}

func TestNotify_OnlyTheSignedInOwnerReachesTheCommandAndTheSnapshot(t *testing.T) {
	h := start(t)

	set := h.command(t, "notify-anon", `{"type":"notify.set","payload":{"disabled":[],"quiet":""}}`)
	snapshot := h.do(t, http.MethodGet, "/api/v1/snapshot/notify", "", nil)

	require.Equal(t, http.StatusUnauthorized, set.StatusCode)
	require.Equal(t, http.StatusUnauthorized, snapshot.StatusCode)
}

func TestNotify_TheHelloNamesTheCommandAndTheSnapshot(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.Subset(t, got, []string{"notify.set", "snapshot.notify"})
}

func TestNotify_ARecordedBriefIsABriefNeedAndTheKindListHasASwitchForIt(t *testing.T) {
	h := start(t)
	h.login(t)
	require.Empty(t, h.needs(t).Needs)

	h.finished.Briefed(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))

	got := h.needs(t).Needs
	require.Len(t, got, 1)
	require.Equal(t, "brief", got[0].Kind)
	require.Equal(t, "brief:2026-12-22", got[0].Key)
	require.Equal(t, "Your morning brief is ready.", got[0].Detail)
	require.Equal(t, "#/brief", got[0].Href)
	require.Contains(t, h.notifySnapshot(t).Kinds, "brief")
	require.Empty(t, h.notifySnapshot(t).Disabled, "a brief is on until the owner switches it off")
}
