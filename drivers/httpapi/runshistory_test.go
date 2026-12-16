package httpapi_test

import (
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type runsPage struct {
	Runs []runShape `json:"runs"`
	Next uint64     `json:"next"`
}

func (h *harness) runsPage(t *testing.T, query string) runsPage {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/runs"+query, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[runsPage](t, resp)
}

func (h *harness) endedRun(t *testing.T, persona string) runShape {
	t.Helper()
	started := h.startRun(t, persona)
	h.rt.last().events <- run.SessionStarted{SessionID: started.ID, Tools: []string{"Read"}, PermissionMode: "default"}
	eventually.Until(t, func() bool { return h.stateOf(t, started.ID) == "live" }, 5e9, 5e6)
	require.Equal(t, http.StatusOK, h.send(t, "run.stop", `{"run_id":"`+started.ID+`"}`).StatusCode)
	return started
}

func (h *harness) stateOf(t *testing.T, id string) string {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/run/"+id+"?limit=1", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[struct {
		Run runShape `json:"run"`
	}](t, resp).Run.State
}

func TestDesk_ListsOnlyTheRunsThatHaveNotEndedAndTheHistoryHoldsTheRest(t *testing.T) {
	h := start(t)
	h.login(t)
	old := h.endedRun(t, "erlich")
	live := h.startRun(t, "jared")

	listed := h.desk(t).Runs
	history := h.runsPage(t, "")

	require.Len(t, listed, 1)
	require.Equal(t, live.ID, listed[0].ID)
	require.Equal(t, []string{live.ID, old.ID}, []string{history.Runs[0].ID, history.Runs[1].ID})
	require.Equal(t, "ended", history.Runs[1].State)
	require.Equal(t, "ended", h.stateOf(t, old.ID), "an ended run stays readable by id")
}

func TestRunsSnapshot_PagesNewestFirstAndFiltersByPersona(t *testing.T) {
	h := start(t)
	h.login(t)
	var ids []string
	for i := range 3 {
		persona := "erlich"
		if i == 1 {
			persona = "jared"
		}
		ids = append(ids, h.endedRun(t, persona).ID)
	}

	first := h.runsPage(t, "?limit=2")
	rest := h.runsPage(t, fmt.Sprintf("?limit=2&before=%d", first.Next))
	erlich := h.runsPage(t, "?persona=erlich")

	require.Equal(t, []string{ids[2], ids[1]}, []string{first.Runs[0].ID, first.Runs[1].ID})
	require.NotZero(t, first.Next)
	require.Len(t, rest.Runs, 1)
	require.Equal(t, ids[0], rest.Runs[0].ID)
	require.Zero(t, rest.Next)
	require.Equal(t, []string{ids[2], ids[0]}, []string{erlich.Runs[0].ID, erlich.Runs[1].ID})
}

func TestRunsSnapshot_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/runs?before=x", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/runs?limit=x", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/runs?persona=Not%20Valid", "", nil), http.StatusBadRequest))
}

func (h *harness) seedEndedRuns(t *testing.T, count int) {
	t.Helper()
	workspace, err := domain.ParseWorkspace("/data/ws/seed")
	require.NoError(t, err)
	model, err := domain.ParseModel("haiku")
	require.NoError(t, err)
	now := time.Now()
	for n := range count {
		started, _ := domain.StartRunInSession(domain.RunID(fmt.Sprintf("00000000-0000-4000-8000-%012d", n+1)), "dinesh", workspace, model, 0, true, "", false, now)
		ended, _, err := started.Stop(domain.ProcessExit{}, now)
		require.NoError(t, err)
		require.NoError(t, h.store.SaveRun(t.Context(), ended))
	}
}

func TestDesk_StaysTheSameSizeWhateverTheHistoryHolds(t *testing.T) {
	h := start(t)
	h.login(t)
	size := func() int {
		resp := h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)
		require.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return len(body)
	}
	empty := size()

	h.seedEndedRuns(t, 400)

	require.Equal(t, empty, size())
	require.Len(t, h.runsPage(t, "?limit=200").Runs, 200)
}

func TestRunsSnapshot_ACursorThatNoStoreCouldHoldIsRefusedNotAnErrorOrAnEmptyPage(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedEndedRuns(t, 3)

	for _, before := range []string{"9223372036854775808", "18446744073709551615"} {
		require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/runs?before="+before, "", nil), http.StatusBadRequest), before)
	}
	require.Len(t, h.runsPage(t, "?before=9223372036854775807").Runs, 3, "the largest cursor a store can hold is a page like any other")
}

func TestRunsSnapshot_APageHoldsAtMostTwoHundredRunsWhateverTheLimitAsks(t *testing.T) {
	h := start(t)
	h.login(t)
	h.seedEndedRuns(t, 230)

	got := h.runsPage(t, "?limit=500")

	require.Len(t, got.Runs, 200)
	require.NotZero(t, got.Next)
	require.Len(t, h.runsPage(t, fmt.Sprintf("?limit=500&before=%d", got.Next)).Runs, 30)
}

func TestHello_ListsTheRunsSnapshot(t *testing.T) {
	h := start(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Contains(t, got["capabilities"], "snapshot.runs")
}
