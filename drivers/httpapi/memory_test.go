package httpapi_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/memory"
)

type emptyLog struct{}

func (emptyLog) Entries(context.Context, domain.PersonaID, domain.Role) ([]memory.LogEntry, error) {
	return []memory.LogEntry{{At: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC), Kind: "task", Subject: "Build the circle", Text: "submitted commit 3fa9c1e"}}, nil
}

type noNotes struct{}

func (noNotes) Save(context.Context, domain.PersonaID, domain.RunID, memory.Note) error { return nil }

func (noNotes) List(_ context.Context, persona domain.PersonaID) ([]memory.Note, error) {
	if persona != "dinesh" {
		return nil, nil
	}
	return []memory.Note{{ID: "personas/dinesh/notes/20261127-093000-cache-keys", Title: "Cache keys", Text: "Keys carry the tenant.", At: time.Date(2026, 11, 27, 9, 30, 0, 0, time.UTC)}}, nil
}

type memoryShape struct {
	PersonaID string `json:"persona_id"`
	Notes     []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"notes"`
	Log []struct {
		Kind    string `json:"kind"`
		Subject string `json:"subject"`
		Text    string `json:"text"`
	} `json:"log"`
}

func TestMemory_TheOwnerSeesAPersonasNotesWithTheirRecordIDAndWorkLogAndAnUnknownPersonaIsNotFound(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/memory/dinesh", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[memoryShape](t, resp)
	require.Equal(t, "dinesh", got.PersonaID)
	require.Len(t, got.Notes, 1)
	require.Equal(t, "personas/dinesh/notes/20261127-093000-cache-keys", got.Notes[0].ID)
	require.Len(t, got.Log, 1)
	require.Equal(t, "submitted commit 3fa9c1e", got.Log[0].Text)
	missing := h.do(t, http.MethodGet, "/api/v1/snapshot/memory/nobody", "", nil)
	require.Equal(t, "not_found", h.code(t, missing, http.StatusNotFound))
}

func TestMemory_AnIDThatIsNotAPersonaIDIsRefusedAtTheEdge(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/memory/..%2F..%2Fx", "", nil)

	require.Equal(t, "invalid", h.code(t, resp, http.StatusBadRequest))
}
