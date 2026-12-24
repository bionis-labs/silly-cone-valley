package httpapi_test

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

type scheduleShape struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Project  string `json:"project"`
	On       bool   `json:"on"`
	State    string `json:"state"`
	MadeBy   string `json:"made_by"`
	NextAt   string `json:"next_at"`
	LastGoal string `json:"last_goal"`
	Readings *struct {
		Holds bool `json:"holds"`
		Rules []struct {
			Value *float64 `json:"value"`
		} `json:"rules"`
	} `json:"readings"`
}

type schedulesShape struct {
	SignalsFolder string          `json:"signals_folder"`
	Schedules     []scheduleShape `json:"schedules"`
}

type fieldRefusal struct {
	Error struct {
		Field string `json:"field"`
	} `json:"error"`
}

func (h *harness) schedules(t *testing.T) schedulesShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/schedules", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[schedulesShape](t, resp)
}

func errorLog(t *testing.T, lines int) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "errors.jsonl")
	var content []byte
	for range lines {
		content = append(content, `{"level":"error"}`+"\n"...)
	}
	require.NoError(t, os.WriteFile(log, content, 0o600))
	return log
}

func TestSchedules_TheOwnerSavesSwitchesRunsAndRemovesOne(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	require.Empty(t, h.schedules(t).Schedules)
	require.NotEmpty(t, h.schedules(t).SignalsFolder)

	resp := h.command(t, "save-1", fmt.Sprintf(`{"type":"schedule.save","payload":{"name":"Errors","action":"goal","project":%q,"instructions":"Fix them.","every":5,"path":%q,"rules":[{"measure":"count","where":"level=error","operator":">=","number":3}]}}`, project.ID, errorLog(t, 3)))
	require.Equal(t, http.StatusOK, resp.StatusCode)
	saved := decode[commandResult[scheduleShape]](t, resp).Result
	require.Equal(t, "owner", saved.MadeBy)
	require.Equal(t, "waiting", saved.State)
	require.NotEmpty(t, saved.NextAt)
	require.Nil(t, saved.Readings)
	ref := fmt.Sprintf(`{"schedule_id":%q}`, saved.ID)

	require.Equal(t, http.StatusBadRequest, h.command(t, "switch-0", `{"type":"schedule.switch","payload":`+ref+`}`).StatusCode)
	off := h.command(t, "switch-1", fmt.Sprintf(`{"type":"schedule.switch","payload":{"schedule_id":%q,"on":false}}`, saved.ID))
	require.Equal(t, "off", decode[commandResult[scheduleShape]](t, off).Result.State)

	ran := h.command(t, "run-1", `{"type":"schedule.run","payload":`+ref+`}`)
	require.Equal(t, http.StatusOK, ran.StatusCode)
	goal := decode[commandResult[scheduleShape]](t, ran).Result.LastGoal
	require.NotEmpty(t, goal)
	require.Equal(t, goal, decode[commandResult[scheduleShape]](t, h.command(t, "run-1", `{"type":"schedule.run","payload":`+ref+`}`)).Result.LastGoal)
	require.Equal(t, saved.ID, h.goalDetail(t, goal).Goal.ScheduleID)

	require.Equal(t, http.StatusOK, h.command(t, "remove-1", `{"type":"schedule.remove","payload":`+ref+`}`).StatusCode)
	require.Empty(t, h.schedules(t).Schedules)
	require.Equal(t, http.StatusNotFound, h.command(t, "remove-2", `{"type":"schedule.remove","payload":`+ref+`}`).StatusCode)
}

func TestSchedules_ARefusalNamesItsFieldAndAPreviewReadsADraft(t *testing.T) {
	h := start(t)
	h.login(t)

	refused := h.command(t, "save-bad", `{"type":"schedule.save","payload":{"name":"x","action":"tell","instructions":"y","every":2000}}`)
	require.Equal(t, http.StatusBadRequest, refused.StatusCode)
	require.Equal(t, "every", decode[fieldRefusal](t, refused).Error.Field)

	headers := map[string]string{"Origin": h.origin, "X-SCV-Client": "1"}
	preview := func(body string) *http.Response {
		return h.do(t, http.MethodPost, "/api/v1/schedules/preview", body, headers)
	}
	read := preview(fmt.Sprintf(`{"path":%q,"rules":[{"measure":"count","operator":">=","number":3}]}`, errorLog(t, 4)))
	require.Equal(t, http.StatusOK, read.StatusCode)
	reading := decode[struct {
		Holds bool `json:"holds"`
		Lines int  `json:"lines"`
		Rules []struct {
			Value float64 `json:"value"`
		} `json:"rules"`
	}](t, read)
	require.True(t, reading.Holds)
	require.Equal(t, 4, reading.Lines)
	require.InDelta(t, 4, reading.Rules[0].Value, 0)

	bad := preview(`{"path":"relative.jsonl","rules":[{"measure":"count","operator":">","number":0}]}`)
	require.Equal(t, http.StatusBadRequest, bad.StatusCode)
	require.Equal(t, "path", decode[fieldRefusal](t, bad).Error.Field)
	require.Equal(t, http.StatusForbidden, h.do(t, http.MethodPost, "/api/v1/schedules/preview", `{}`, nil).StatusCode)
}

func TestSchedules_NeedASession(t *testing.T) {
	h := start(t)

	require.Equal(t, http.StatusUnauthorized, h.do(t, http.MethodGet, "/api/v1/snapshot/schedules", "", nil).StatusCode)
}
