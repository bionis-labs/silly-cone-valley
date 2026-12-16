package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type monitorShape struct {
	PersonaID string            `json:"persona_id"`
	TaskID    string            `json:"task_id"`
	Roots     []json.RawMessage `json:"roots"`
	More      bool              `json:"more"`
}

func TestMonitorSnapshot_ASignedInOwnerGetsAnEmptyScreenForSomeoneWithNoTask(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/monitor?persona=jared", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[monitorShape](t, resp)
	require.Equal(t, "jared", got.PersonaID)
	require.Empty(t, got.TaskID)
	require.NotNil(t, got.Roots)
	require.Empty(t, got.Roots)
}

func TestMonitorSnapshot_NeedsTheOwnersSessionAndAPersona(t *testing.T) {
	h := start(t)
	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/monitor?persona=jared", "", nil).StatusCode)
	h.login(t)
	require.Equal(t, http.StatusBadRequest, h.do(t, http.MethodGet, "/api/v1/snapshot/monitor", "", nil).StatusCode)
}
