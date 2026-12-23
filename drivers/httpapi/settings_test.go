package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

var stubSettingsFacts = settings.Facts{
	Models:         settings.Models{Host: "opus", Builder: "sonnet", Reviewer: "opus", Fast: "haiku", Deep: "opus-deep"},
	Windows:        settings.Windows{Builder: 200000},
	BuilderMemory:  true,
	ReviewerMemory: true,
	BuilderCompact: true,
	Breakers:       true,
	Standup:        settings.Standup{At: 9 * 60},
	Team:           "host",
	LogLevel:       "INFO",
	MaxLive:        2,
	Set:            map[string]bool{"SCV_MODEL_BUILDER": true},
}

type memorySettings struct {
	overrides domain.LiveOverrides
	fail      error
}

func (m *memorySettings) Load(context.Context) (domain.LiveOverrides, bool, error) {
	return m.overrides, true, nil
}

func (m *memorySettings) Save(_ context.Context, o domain.LiveOverrides) error {
	if m.fail != nil {
		return m.fail
	}
	m.overrides = o
	return nil
}

type settingsShape struct {
	Entries []struct {
		Group    string `json:"group"`
		Key      string `json:"key"`
		Label    string `json:"label"`
		Value    string `json:"value"`
		Variable string `json:"variable"`
		Source   string `json:"source"`
		Editable bool   `json:"editable"`
		Input    string `json:"input"`
	} `json:"entries"`
}

func (s settingsShape) entry(t *testing.T, key string) int {
	t.Helper()
	for i, e := range s.Entries {
		if e.Key == key {
			return i
		}
	}
	t.Fatalf("no entry %s", key)
	return -1
}

func TestSettingsSet_ChangesALiveSettingNamesItsSourceAndNullGoesBackToTheDefault(t *testing.T) {
	h := start(t)
	h.login(t)
	before := decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil))
	live := before.Entries[before.entry(t, "max_live")]
	require.True(t, live.Editable)
	require.Equal(t, "default", live.Source)
	require.Equal(t, "2", live.Input, "the harness runs with a cap of 2")
	require.Equal(t, "environment", before.Entries[before.entry(t, "model_builder")].Source)
	require.False(t, before.Entries[before.entry(t, "model_builder")].Editable)
	require.False(t, before.Entries[before.entry(t, "standup_at")].Editable)

	resp := h.send(t, "settings.set", `{"key":"max_live","value":"3"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[commandResult[settingsShape]](t, resp).Result
	changed := got.Entries[got.entry(t, "max_live")]
	require.Equal(t, "3", changed.Value)
	require.Equal(t, "settings", changed.Source)
	require.Equal(t, got, decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil)))
	require.Equal(t, 3, decode[struct {
		MaxLive int `json:"max_live"`
	}](t, h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)).MaxLive, "the run service reads it at once")

	require.Equal(t, http.StatusOK, h.send(t, "settings.set", `{"key":"model_deep","value":"claude-opus-4-1"}`).StatusCode)
	require.Equal(t, http.StatusOK, h.send(t, "persona.set_model", `{"persona_id":"richard","tier":"deep"}`).StatusCode)
	require.Equal(t, "claude-opus-4-1", h.detail(t, "richard").Model.Effective, "a tier follows the live model")

	require.Equal(t, http.StatusOK, h.send(t, "settings.set", `{"key":"max_live","value":null}`).StatusCode)
	reset := decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil))
	require.Equal(t, "default", reset.Entries[reset.entry(t, "max_live")].Source)
	require.Equal(t, "2", reset.Entries[reset.entry(t, "max_live")].Value)
}

func TestSettingsSet_RefusesAKeyThatIsNotLiveAndAValueOfTheWrongShape(t *testing.T) {
	h := start(t)
	h.login(t)

	for payload, field := range map[string]string{
		`{"key":"standup_at","value":"07:00"}`: "key",
		`{"key":"model_host","value":"opus"}`:  "key",
		`{"key":"max_live","value":"-1"}`:      "value",
		`{"key":"max_live","value":4}`:         "value",
		`{"key":"breakers","value":"maybe"}`:   "value",
		`{"key":"model_fast","value":"-p"}`:    "model",
		`{"key":"max_live"}`:                   "value",
	} {
		code, message, got := h.refusal(t, "settings.set", payload, http.StatusBadRequest)
		require.Equal(t, "invalid", code, payload)
		require.Equal(t, field, got, payload)
		require.NotEmpty(t, message, payload)
	}
	after := decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil))
	for _, e := range after.Entries {
		require.NotEqual(t, "settings", e.Source, e.Key)
	}
}

func TestSettingsSnapshot_NeedsASession(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil).StatusCode)
}

func TestSettingsSnapshot_NamesEveryValueAndItsVariable(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[settingsShape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil))

	require.Len(t, got.Entries, 22)
	for _, e := range got.Entries {
		require.True(t, strings.HasPrefix(e.Variable, "SCV_"), e.Key)
		require.NotEmpty(t, e.Value, e.Key)
	}
	require.Equal(t, "SCV_MODEL_HOST", got.Entries[0].Variable)
	require.Equal(t, "opus", got.Entries[0].Value)
}

func TestSettingsSnapshot_HoldsNothingButTheEntries(t *testing.T) {
	h := start(t)
	h.login(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/snapshot/settings", "", nil))

	require.Len(t, got, 1)
	require.Contains(t, got, "entries")
}

func TestSettingsSnapshot_IsPlainReadOnlyJSON(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodPost, "/api/v1/snapshot/settings", "{}", nil)

	require.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}
