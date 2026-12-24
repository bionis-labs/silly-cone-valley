package e2e_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type breakerWorld struct {
	*taskWorld
	a *api
}

func newBreakerWorld(t *testing.T, scenario string, tune func(*config.Config)) *breakerWorld {
	t.Helper()
	once := filepath.Join(t.TempDir(), "once")
	w := newTaskWorldTuned(t, false, tune, "SCV_FAKE_CLAUDE="+scenario, "SCV_FAKE_ONCE_FILE="+once)
	return &breakerWorld{taskWorld: w, a: serveAPI(t, w)}
}

type breakerTask struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Run       string `json:"run_id"`
	Attempts  int    `json:"attempts"`
	Blocker   string `json:"blocker"`
	Frozen    string `json:"frozen"`
	Attention string `json:"attention"`
}

type breakerRunPage struct {
	Run struct {
		State string `json:"state"`
	} `json:"run"`
	Events []struct {
		Type string         `json:"type"`
		Data jsontext.Value `json:"data"`
	} `json:"events"`
}

type tripData struct {
	Breaker  string `json:"breaker"`
	Action   string `json:"action"`
	Tool     string `json:"tool"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
	Enforced bool   `json:"enforced"`
}

func (bw *breakerWorld) begin(t *testing.T) string {
	t.Helper()
	started, err := bw.b.Work.Start(t.Context(), work.StartInput{TaskID: bw.task.ID, PersonaID: "erlich"})
	require.NoError(t, err)
	return started.Run
}

func (bw *breakerWorld) onBoard(t *testing.T) breakerTask {
	t.Helper()
	var board struct {
		Tasks []breakerTask `json:"tasks"`
	}
	bw.a.get("/api/v1/snapshot/board", &board)
	for _, task := range board.Tasks {
		if task.ID == bw.task.ID {
			return task
		}
	}
	require.FailNow(t, "the task is not on the board")
	return breakerTask{}
}

func (bw *breakerWorld) awaitBoard(t *testing.T, what string, ok func(breakerTask) bool) breakerTask {
	t.Helper()
	eventually.Until(t, func() bool { return ok(bw.onBoard(t)) }, time.Minute, 50*time.Millisecond, what)
	return bw.onBoard(t)
}

func (bw *breakerWorld) runPage(t *testing.T, id string) breakerRunPage {
	t.Helper()
	var page breakerRunPage
	bw.a.get("/api/v1/snapshot/run/"+id+"?limit=1000", &page)
	return page
}

func (p breakerRunPage) trips(t *testing.T) []tripData {
	t.Helper()
	var trips []tripData
	for _, e := range p.Events {
		if e.Type != "run.breaker_tripped" {
			continue
		}
		var trip tripData
		require.NoError(t, json.Unmarshal(e.Data, &trip))
		trips = append(trips, trip)
	}
	return trips
}

func (p breakerRunPage) refusals() string {
	var said []string
	for _, e := range p.Events {
		if e.Type == "run.message" && strings.Contains(string(e.Data), "refused: ") {
			said = append(said, string(e.Data))
		}
	}
	return strings.Join(said, "\n")
}

func (bw *breakerWorld) taskEvents(t *testing.T) []string {
	t.Helper()
	var types []string
	for _, e := range bw.a.taskPage(bw.task.ID).Events {
		types = append(types, e.Type)
	}
	return types
}

func (bw *breakerWorld) restart(t *testing.T) string {
	t.Helper()
	start := fmt.Sprintf(`{"task_id":%q,"persona_id":"erlich"}`, bw.task.ID)
	eventually.Until(t, func() bool {
		status, body := bw.a.command("task.start", start)
		require.True(t, status == http.StatusOK || status == http.StatusConflict, "task.start: %d %s", status, body)
		return status == http.StatusOK
	}, 10*time.Second, 50*time.Millisecond, "the persona is free to start again once its run has ended")
	task := bw.awaitBoard(t, "the task runs again", func(task breakerTask) bool { return task.State == "active" })
	require.Equal(t, 2, task.Attempts)
	return task.Run
}

func (bw *breakerWorld) finishSecondRun(t *testing.T, second string) {
	t.Helper()
	eventually.Until(t, func() bool {
		detail, err := bw.b.Run.Detail(t.Context(), second, 0, 1)
		return err == nil && detail.Run.State == "live" && !detail.Run.TurnRunning
	}, time.Minute, 50*time.Millisecond, "the second run does its work and ends its turn")
	require.Empty(t, bw.runPage(t, second).trips(t), "the second run is an ordinary run")
	bw.commit(t, "result.txt")
	require.NoError(t, bw.b.Run.Send(t.Context(), second, submitMet))
	bw.await(t, "verified")
}

func TestBreakersWalk_ARunThatRepeatsOneCallIsSteeredAtFiveStoppedAtEightAndItsTaskIsBlockedWithTheReason(t *testing.T) {
	t.Parallel()
	bw := newBreakerWorld(t, "loop", nil)

	first := bw.begin(t)
	blocked := bw.awaitBoard(t, "the task is blocked", func(task breakerTask) bool { return task.Attention == "blocked" })

	require.Equal(t, "ready", blocked.State)
	require.Empty(t, blocked.Run)
	require.Equal(t, "Stopped: repeated the same call 8 times", blocked.Blocker)
	require.Equal(t, 1, blocked.Attempts)
	eventually.Until(t, func() bool { return bw.runPage(t, first).Run.State == "ended" }, time.Minute, 50*time.Millisecond, "the run ends")
	page := bw.runPage(t, first)
	require.Equal(t, []tripData{
		{Breaker: "tool_loop", Action: "steer", Tool: "Bash", Count: 5, Detail: "repeated the same call 5 times", Enforced: true},
		{Breaker: "tool_loop", Action: "steer", Tool: "Bash", Count: 6, Detail: "repeated the same call 6 times", Enforced: true},
		{Breaker: "tool_loop", Action: "steer", Tool: "Bash", Count: 7, Detail: "repeated the same call 7 times", Enforced: true},
		{Breaker: "tool_loop", Action: "stop", Tool: "Bash", Count: 8, Detail: "repeated the same call 8 times", Enforced: true},
	}, page.trips(t))
	require.Contains(t, page.refusals(), "refused: You have made this exact call 5 times with the same arguments; do not repeat it", "the steer reached the model as the answer to its fifth call")
	require.Contains(t, page.refusals(), "refused: Stopped: repeated the same call 8 times. This run is being stopped.", "the eighth call was refused too")
	require.Contains(t, bw.taskEvents(t), "task.blocked")

	second := bw.restart(t)
	require.NotEqual(t, first, second)
	bw.finishSecondRun(t, second)
}

func TestBreakersWalk_TenFailedToolCallsInARowStopTheRunAndBlockTheTaskWithToolFailure(t *testing.T) {
	t.Parallel()
	bw := newBreakerWorld(t, "errors", nil)

	first := bw.begin(t)
	blocked := bw.awaitBoard(t, "the task is blocked", func(task breakerTask) bool { return task.Attention == "blocked" })

	require.Equal(t, "Stopped: 10 tool calls failed or were refused in a row", blocked.Blocker)
	eventually.Until(t, func() bool { return bw.runPage(t, first).Run.State == "ended" }, time.Minute, 50*time.Millisecond, "the run ends")
	require.Equal(t, []tripData{{Breaker: "tool_failure", Action: "stop", Count: 10, Detail: "10 tool calls failed or were refused in a row", Enforced: true}}, bw.runPage(t, first).trips(t))

	second := bw.restart(t)
	bw.finishSecondRun(t, second)
}

func TestBreakersWalk_ARunThatKeepsTryingTheLaunchTokenIsNeverFrozenAndCarriesOn(t *testing.T) {
	t.Parallel()
	bw := newBreakerWorld(t, "badagent", nil)

	run := bw.begin(t)
	eventually.Until(t, func() bool {
		detail, err := bw.b.Run.Detail(t.Context(), run, 0, 1)
		return err == nil && detail.Run.State == "live" && !detail.Run.TurnRunning && detail.Run.Turns == 1
	}, time.Minute, 50*time.Millisecond, "the run tries the token six times and finishes its turn")

	require.Empty(t, bw.runPage(t, run).trips(t))
	require.Equal(t, "active", bw.onBoard(t).State)
	require.Empty(t, bw.onBoard(t).Attention)
	require.NotContains(t, bw.taskEvents(t), "task.frozen")
	bw.commit(t, "result.txt")
	require.NoError(t, bw.b.Run.Send(t.Context(), run, submitMet))
	bw.await(t, "verified")
}

func TestBreakersWalk_ALongRunOfManyDifferentCallsAndRepeatsBelowTheLimitsIsNeverTouched(t *testing.T) {
	t.Parallel()
	bw := newBreakerWorld(t, "busy", nil)

	run := bw.begin(t)
	eventually.Until(t, func() bool {
		detail, err := bw.b.Run.Detail(t.Context(), run, 0, 1)
		return err == nil && detail.Run.State == "live" && !detail.Run.TurnRunning && detail.Run.Turns == 1
	}, time.Minute, 50*time.Millisecond, "the run does all its work")

	page := bw.runPage(t, run)
	require.Empty(t, page.trips(t))
	require.Empty(t, page.refusals(), "no call was refused")
	require.Equal(t, "active", bw.onBoard(t).State)
	require.Empty(t, bw.onBoard(t).Attention)
	bw.commit(t, "result.txt")
	require.NoError(t, bw.b.Run.Send(t.Context(), run, submitMet))
	bw.await(t, "verified")
}

func TestBreakersWalk_WithSCVBreakersOffTheTripsAreOnlyRecordedAndTheRunIsLeftAlone(t *testing.T) {
	t.Parallel()
	bw := newBreakerWorld(t, "loop", func(cfg *config.Config) { cfg.Breakers = false })

	run := bw.begin(t)
	eventually.Until(t, func() bool {
		detail, err := bw.b.Run.Detail(t.Context(), run, 0, 1)
		return err == nil && detail.Run.State == "live" && !detail.Run.TurnRunning && detail.Run.Turns == 1
	}, time.Minute, 50*time.Millisecond, "the run loops to its end")

	page := bw.runPage(t, run)
	trips := page.trips(t)
	require.Len(t, trips, 4, "three steers and the one stop")
	for _, trip := range trips {
		require.False(t, trip.Enforced)
	}
	require.Empty(t, page.refusals(), "no call was refused")
	task := bw.onBoard(t)
	require.Equal(t, "active", task.State)
	require.Empty(t, task.Blocker)
}
