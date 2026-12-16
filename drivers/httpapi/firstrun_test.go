package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type firstRunShape struct {
	State string `json:"state"`
}

type deskWithFirstRun struct {
	FirstRun firstRunShape `json:"first_run"`
}

func (h *harness) firstRunOnDesk(t *testing.T) string {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[deskWithFirstRun](t, resp).FirstRun.State
}

func TestFirstRun_TheDeskSaysOpenUntilTheOwnerEndsIt(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, "open", h.firstRunOnDesk(t))
}

func TestFirstRun_FinishingAndSkippingAreRecordedOnceAndTheFirstAnswerStays(t *testing.T) {
	h := start(t)
	h.login(t)

	skipped := h.send(t, "firstrun.close", `{"how":"skipped"}`)
	require.Equal(t, http.StatusOK, skipped.StatusCode)
	require.Equal(t, "skipped", decode[commandResult[firstRunShape]](t, skipped).Result.State)
	finished := h.send(t, "firstrun.close", `{"how":"finished"}`)
	require.Equal(t, http.StatusOK, finished.StatusCode)
	require.Equal(t, "skipped", decode[commandResult[firstRunShape]](t, finished).Result.State)

	require.Equal(t, "skipped", h.firstRunOnDesk(t))
}

func TestFirstRun_APayloadItDoesNotKnowOrAWayToEndItDoesNotKnowIsInvalid(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, payload := range []string{`{}`, `{"how":"open"}`, `{"how":"Finished"}`, `{"how":"finished","extra":1}`, `{"how":7}`} {
		require.Equal(t, "invalid", h.code(t, h.send(t, "firstrun.close", payload), http.StatusBadRequest), payload)
	}
	require.Equal(t, "open", h.firstRunOnDesk(t))
}

func TestFirstRun_TheCommandIsAdvertisedAndNeedsASession(t *testing.T) {
	h := start(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))
	require.Contains(t, got["capabilities"], "firstrun.close")

	resp := h.send(t, "firstrun.close", `{"how":"finished"}`)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
