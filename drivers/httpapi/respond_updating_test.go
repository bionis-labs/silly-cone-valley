package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestFail_ACLIBeingUpdatedIsNotAnsweredAsABusyPersona(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/commands", nil)

	(&Server{}).fail(recorder, request, fmt.Errorf("%w: %w", run.ErrBeingUpdated, run.ErrRunBusy))

	require.Equal(t, http.StatusConflict, recorder.Code)
	require.Contains(t, recorder.Body.String(), `"code":"being_updated"`)
}
