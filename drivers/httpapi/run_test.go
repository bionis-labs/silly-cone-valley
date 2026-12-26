package httpapi_test

import (
	"bufio"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type commandResult[T any] struct {
	Accepted bool `json:"accepted"`
	Result   T    `json:"result"`
}

type runShape struct {
	ID        string `json:"id"`
	PersonaID string `json:"persona_id"`
	State     string `json:"state"`
	Workspace string `json:"workspace"`
	Approvals []any  `json:"approvals"`
}

type failure struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (h *harness) send(t *testing.T, kind, payload string) *http.Response {
	t.Helper()
	h.keys++
	return h.confirmed(t, fmt.Sprintf("run-key-%d", h.keys), fmt.Sprintf(`{"type":%q,"payload":%s}`, kind, payload))
}

func (h *harness) startRun(t *testing.T, persona string) runShape {
	t.Helper()
	resp := h.send(t, "thread.send", fmt.Sprintf(`{"persona_id":%q,"text":"hello"}`, persona))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	sent := decode[commandResult[struct {
		RunID string `json:"run_id"`
	}]](t, resp).Result
	require.NotEmpty(t, sent.RunID, "the message started the persona's conversation")
	return runShape{ID: sent.RunID, PersonaID: persona}
}

func (h *harness) queuedFor(t *testing.T, persona string) {
	t.Helper()
	resp := h.send(t, "thread.send", fmt.Sprintf(`{"persona_id":%q,"text":"hi"}`, persona))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	sent := decode[commandResult[struct {
		RunID  string `json:"run_id"`
		Queued bool   `json:"queued"`
	}]](t, resp).Result
	require.True(t, sent.Queued, "no run could start, so the message waits")
	require.Empty(t, sent.RunID)
}

func (h *harness) code(t *testing.T, resp *http.Response, status int) string {
	t.Helper()
	require.Equal(t, status, resp.StatusCode)
	return decode[failure](t, resp).Error.Code
}

type desk struct {
	AsOfSeq    uint64     `json:"as_of_seq"`
	LanePaused bool       `json:"lane_paused"`
	MaxLive    int        `json:"max_live"`
	Runs       []runShape `json:"runs"`
}

func (h *harness) desk(t *testing.T) desk {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/desk", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[desk](t, resp)
}

func TestHello_ListsTheRunCapabilities(t *testing.T) {
	h := start(t)

	got := decode[map[string]any](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil))

	require.Subset(t, got["capabilities"], []any{"run.send", "approval.decide", "snapshot.desk", "live.run", "task.approve", "project.add", "snapshot.usage"})
}

func TestDesk_ShowsTheRunAMessageStarted(t *testing.T) {
	h := start(t)
	h.login(t)

	started := h.startRun(t, "erlich")

	got := h.desk(t)
	require.Equal(t, 2, got.MaxLive)
	require.False(t, got.LanePaused)
	require.Len(t, got.Runs, 1)
	require.Equal(t, started.ID, got.Runs[0].ID)
	require.Equal(t, "erlich", got.Runs[0].PersonaID)
	require.NotEmpty(t, got.Runs[0].Workspace)
	require.Empty(t, got.Runs[0].Approvals)
	require.NotZero(t, got.AsOfSeq)
}

func TestThreadSend_ReplaysOnTheSameKeyAndStartsOnce(t *testing.T) {
	h := start(t)
	h.login(t)
	body := `{"type":"thread.send","payload":{"persona_id":"erlich","text":"hello"}}`

	first := h.command(t, "same-key", body)
	second := h.command(t, "same-key", body)

	require.Equal(t, "false", first.Header.Get("Idempotent-Replayed"))
	require.Equal(t, "true", second.Header.Get("Idempotent-Replayed"))
	require.Len(t, h.desk(t).Runs, 1)
}

func TestRunCommands_RefusalsCarryTheirOwnCodes(t *testing.T) {
	h := start(t)
	h.login(t)
	const missing = "00000000-0000-4000-8000-0000000000ff"
	cases := []struct {
		name, kind, payload, code string
		status                    int
	}{
		{"an unknown member", "run.send", `{"run_id":"` + missing + `","text":"x","extra":1}`, "invalid", http.StatusBadRequest},
		{"a run id that is not an id", "run.send", `{"run_id":"nope","text":"x"}`, "invalid", http.StatusBadRequest},
		{"send to an unknown run", "run.send", `{"run_id":"` + missing + `","text":"x"}`, "unknown_run", http.StatusNotFound},
		{"interrupt an unknown run", "run.interrupt", `{"run_id":"` + missing + `"}`, "unknown_run", http.StatusNotFound},
		{"stop an unknown run", "run.stop", `{"run_id":"` + missing + `"}`, "unknown_run", http.StatusNotFound},
		{"stop background work of an unknown run", "run.stop_background", `{"run_id":"` + missing + `","work_id":"b1"}`, "unknown_run", http.StatusNotFound},
		{"resume an unknown run", "run.resume", `{"run_id":"` + missing + `"}`, "unknown_run", http.StatusNotFound},
		{"decide an unknown approval", "approval.decide", `{"approval_id":"` + missing + `","decision":"allow"}`, "not_found", http.StatusNotFound},
		{"decide with an unknown decision", "approval.decide", `{"approval_id":"` + missing + `","decision":"maybe"}`, "invalid", http.StatusBadRequest},
		{"an unknown command", "run.explode", `{}`, "invalid", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.code, h.code(t, h.send(t, c.kind, c.payload), c.status))
		})
	}
}

func TestThreadSend_PastTheCapTheMessageWaits(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")
	h.startRun(t, "jared")

	h.queuedFor(t, "richard")
}

func TestThreadSend_ARuntimeThatWillNotStartIsABadGateway(t *testing.T) {
	h := start(t)
	h.login(t)
	h.rt.startErr = run.ErrStartFailed

	require.Equal(t, "start_failed", h.code(t, h.send(t, "thread.send", `{"persona_id":"erlich","text":"x"}`), http.StatusBadGateway))
}

func TestLane_AFailedLoginPausesStartsUntilTheOwnerConfirms(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")
	h.rt.last().events <- run.Status{Kind: run.StatusAuthFailed}
	eventually.Until(t, func() bool { return h.desk(t).LanePaused }, 5e9, 5e6)

	h.queuedFor(t, "richard")
	require.Equal(t, http.StatusOK, h.send(t, "lane.confirm_login", `{}`).StatusCode)
	require.False(t, h.desk(t).LanePaused)
	h.startRun(t, "jared")
}

func TestRunCommands_InterruptAndStopAnswerAndEndTheRun(t *testing.T) {
	h := start(t)
	h.login(t)
	started := h.startRun(t, "erlich")
	h.rt.last().events <- run.SessionStarted{SessionID: started.ID, Tools: []string{"Read"}, PermissionMode: "default"}
	eventually.Until(t, func() bool { return h.desk(t).Runs[0].State == "live" }, 5e9, 5e6)

	resp := h.send(t, "run.stop", `{"run_id":"`+started.ID+`"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Empty(t, h.desk(t).Runs, "an ended run leaves the desk")
	require.Equal(t, "ended", h.runsPage(t, "").Runs[0].State)
	require.Equal(t, "conflict", h.code(t, h.send(t, "run.interrupt", `{"run_id":"`+started.ID+`"}`), http.StatusConflict))
}

func TestRunSnapshot_PagesTheRunsOwnEvents(t *testing.T) {
	h := start(t)
	h.login(t)
	started := h.startRun(t, "erlich")
	h.startRun(t, "jared")
	type page struct {
		Run       runShape         `json:"run"`
		Events    []map[string]any `json:"events"`
		NextAfter uint64           `json:"next_after"`
		More      bool             `json:"more"`
	}

	first := decode[page](t, h.do(t, http.MethodGet, "/api/v1/snapshot/run/"+started.ID+"?limit=1", "", nil))

	require.Equal(t, started.ID, first.Run.ID)
	require.Len(t, first.Events, 1)
	require.Equal(t, "run.started", first.Events[0]["type"])
	require.True(t, first.More)
	rest := decode[page](t, h.do(t, http.MethodGet, fmt.Sprintf("/api/v1/snapshot/run/%s?after=%d", started.ID, first.NextAfter), "", nil))
	require.Len(t, rest.Events, 1)
	require.Equal(t, "run.message", rest.Events[0]["type"])
	require.False(t, rest.More)
	require.Greater(t, rest.NextAfter, first.NextAfter)
}

func TestRunSnapshot_Refusals(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, "unknown_run", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/run/00000000-0000-4000-8000-0000000000ff", "", nil), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/run/nope", "", nil), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.do(t, http.MethodGet, "/api/v1/snapshot/run/00000000-0000-4000-8000-0000000000ff?after=x", "", nil), http.StatusBadRequest))
}

func TestLive_StreamsDeltasAndEndsWhenTheRunStops(t *testing.T) {
	h := start(t)
	h.login(t)
	started := h.startRun(t, "erlich")
	resp := h.do(t, http.MethodGet, "/api/v1/live/"+started.ID, "", nil)
	require.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	sc := bufio.NewScanner(resp.Body)

	h.rt.last().events <- run.Delta{Text: "he"}
	name, data := readEvent(t, sc)
	require.Equal(t, "delta", name)
	var delta struct {
		RunID string    `json:"run_id"`
		Text  string    `json:"text"`
		At    time.Time `json:"at"`
	}
	require.NoError(t, json.Unmarshal([]byte(data), &delta))
	require.Equal(t, started.ID, delta.RunID)
	require.Equal(t, "he", delta.Text)
	require.False(t, delta.At.IsZero())

	require.Equal(t, http.StatusOK, h.send(t, "run.stop", `{"run_id":"`+started.ID+`"}`).StatusCode)
	for sc.Scan() {
	}
}

func TestLive_AnUnknownRunIsNotFound(t *testing.T) {
	h := start(t)
	h.login(t)

	require.Equal(t, "unknown_run", h.code(t, h.do(t, http.MethodGet, "/api/v1/live/00000000-0000-4000-8000-0000000000ff", "", nil), http.StatusNotFound))
}

func TestMetrics_AreNullWhenThereIsNothingToDivideBy(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")

	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/metrics", "", nil)

	require.Equal(t, http.StatusOK, resp.StatusCode)
	got := decode[map[string]any](t, resp)
	require.EqualValues(t, 0, got["cards_opened"])
	require.Nil(t, got["cards_per_agent_hour"])
	require.Nil(t, got["median_decision_seconds"])
}

func TestFootprint_ListsWhatIsCheckedAndWhatIsNot(t *testing.T) {
	h := start(t)
	h.login(t)
	h.startRun(t, "erlich")
	type folder struct {
		Path      string `json:"path"`
		SizeBytes int64  `json:"size_bytes"`
	}
	type checked struct {
		Title    string `json:"title"`
		Expected int    `json:"expected"`
		Found    int    `json:"found"`
	}
	type unchecked struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	}
	type shape struct {
		App       folder      `json:"app_folder"`
		Checked   []checked   `json:"checked"`
		Unchecked []unchecked `json:"unchecked"`
	}

	got := decode[shape](t, h.do(t, http.MethodGet, "/api/v1/snapshot/footprint", "", nil))

	require.Equal(t, "/data", got.App.Path)
	require.EqualValues(t, 2048, got.App.SizeBytes)
	require.Equal(t, "Claude transcripts", got.Checked[0].Title)
	require.Equal(t, 1, got.Checked[0].Expected)
	require.Equal(t, 1, got.Checked[0].Found)
	require.NotEmpty(t, got.Unchecked)
}

func TestRunRoutes_NeedASession(t *testing.T) {
	h := start(t)

	for _, path := range []string{"/api/v1/snapshot/desk", "/api/v1/snapshot/runs", "/api/v1/snapshot/metrics", "/api/v1/snapshot/footprint", "/api/v1/snapshot/run/x", "/api/v1/live/x"} {
		require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, path, "", nil).StatusCode, path)
	}
}

func TestLane_ConfirmLoginNeedsNoPayload(t *testing.T) {
	h := start(t)
	h.login(t)

	resp := h.command(t, "no-payload", `{"type":"lane.confirm_login"}`)

	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRunSnapshot_PastTheLastEventTheCursorStaysWhereItWas(t *testing.T) {
	h := start(t)
	h.login(t)
	started := h.startRun(t, "erlich")
	type page struct {
		Events    []map[string]any `json:"events"`
		NextAfter uint64           `json:"next_after"`
		More      bool             `json:"more"`
	}

	got := decode[page](t, h.do(t, http.MethodGet, "/api/v1/snapshot/run/"+started.ID+"?after=9999", "", nil))

	require.Empty(t, got.Events)
	require.Equal(t, uint64(9999), got.NextAfter)
	require.False(t, got.More)
}
