package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

type threadPageShape struct {
	threadShape
	Next string `json:"next"`
}

func (h *harness) threadPage(t *testing.T, persona, query string) (threadPageShape, int) {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/thread/"+persona+query, "", nil)
	if resp.StatusCode != http.StatusOK {
		return threadPageShape{}, resp.StatusCode
	}
	return decode[threadPageShape](t, resp), resp.StatusCode
}

func TestThread_OlderConversationComesInPagesOfRunsWithACursorAndNothingIsLeftOut(t *testing.T) {
	h := start(t)
	h.login(t)
	for range 3 {
		h.endedRun(t, "erlich")
	}

	first, _ := h.threadPage(t, "erlich", "?limit=1")
	require.NotEmpty(t, first.Next)
	second, _ := h.threadPage(t, "erlich", "?limit=1&before="+first.Next)
	require.NotEmpty(t, second.Next)
	third, _ := h.threadPage(t, "erlich", "?limit=1&before="+second.Next)
	whole, _ := h.threadPage(t, "erlich", "")

	require.Empty(t, third.Next, "the last page has no cursor")
	require.Empty(t, whole.Next)
	require.Len(t, whole.Items, 3)
	for _, page := range []threadPageShape{first, second, third} {
		require.Len(t, page.Items, 1)
	}
	require.Equal(t, "erlich", second.PersonaID)
}

func TestThread_ACursorThatIsNotOneTheThreadGaveOutOrALimitThatIsNotANumberIsRefused(t *testing.T) {
	h := start(t)
	h.login(t)

	for _, query := range []string{"?before=banana", "?before=0-5", "?before=1-2-3", "?limit=lots", "?limit=-4"} {
		_, status := h.threadPage(t, "erlich", query)
		require.Equal(t, http.StatusBadRequest, status, query)
	}
}
