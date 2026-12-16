package httpapi_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

type autoSettingsShape struct {
	On          bool     `json:"on"`
	MaxItems    int      `json:"max_items"`
	MaxSize     string   `json:"max_size"`
	Kinds       []string `json:"kinds"`
	HoldSeconds int      `json:"hold_seconds"`
}

var defaultAutoShape = autoSettingsShape{On: true, MaxItems: 12, MaxSize: "L", Kinds: []string{"code", "document", "research"}, HoldSeconds: 30}

type autoProjectShape struct {
	ID           string            `json:"id"`
	AutoApproval autoSettingsShape `json:"auto_approval"`
	LastCheck    *struct {
		GoalID     string `json:"goal_id"`
		Brief      string `json:"brief"`
		State      string `json:"state"`
		Qualified  bool   `json:"qualified"`
		Reason     string `json:"reason"`
		Held       bool   `json:"held"`
		ApprovedBy string `json:"approved_by"`
	} `json:"last_check"`
}

type autoGoalShape struct {
	ID           string `json:"id"`
	State        string `json:"state"`
	AutoApproval struct {
		Checked    bool    `json:"checked"`
		Reason     string  `json:"reason"`
		HeldUntil  *string `json:"held_until"`
		ApprovedBy string  `json:"approved_by"`
		Note       string  `json:"note"`
	} `json:"auto_approval"`
}

var holdStart = time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)

func checkWith(verdict domain.AutoApprovalVerdict) func(domain.Goal) (domain.Goal, []domain.Event, error) {
	return func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.CheckAutoApproval(verdict, holdStart)
	}
}

func qualifyingFor() domain.AutoApprovalVerdict {
	return domain.AutoApproval(domain.AutoApprovalCase{Floor: domain.Cast(), Plan: twoStepPlan(), Settings: domain.DefaultAutoApproval()})
}

func (h *harness) autoBoard(t *testing.T) []autoProjectShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/board", "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[struct {
		Projects []autoProjectShape `json:"projects"`
	}](t, resp).Projects
}

func (h *harness) autoGoal(t *testing.T, id string) autoGoalShape {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/goal/"+id, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[struct {
		Goal autoGoalShape `json:"goal"`
	}](t, resp).Goal
}

func TestSetAutoApproval_SavesTheSwitchAndLimitsAndANewProjectStartsWithThemOn(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	require.Equal(t, defaultAutoShape, h.autoBoard(t)[0].AutoApproval)

	resp := h.send(t, "project.set_auto_approval", fmt.Sprintf(`{"project_id":%q,"on":false,"max_items":30,"max_size":"M","kinds":["research","code"],"hold_seconds":90}`, project.ID))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	want := autoSettingsShape{On: false, MaxItems: 30, MaxSize: "M", Kinds: []string{"code", "research"}, HoldSeconds: 90}
	require.Equal(t, want, decode[commandResult[autoProjectShape]](t, resp).Result.AutoApproval)
	require.Equal(t, want, h.autoBoard(t)[0].AutoApproval)
}

func TestSetAutoApproval_ARequestWithNoHoldKeepsTheProjectsHoldAndAHoldOfNoneIsKept(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)

	none := h.send(t, "project.set_auto_approval", fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"S","kinds":["code"],"hold_seconds":0}`, project.ID))
	unsaid := h.send(t, "project.set_auto_approval", fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":5,"max_size":"S","kinds":["code"]}`, project.ID))

	require.Equal(t, http.StatusOK, none.StatusCode)
	require.Equal(t, http.StatusOK, unsaid.StatusCode)
	require.Equal(t, autoSettingsShape{On: true, MaxItems: 5, MaxSize: "S", Kinds: []string{"code"}, HoldSeconds: 0}, h.autoBoard(t)[0].AutoApproval)
}

func TestSetAutoApproval_RefusesBadLimitsWithTheirFieldAndAnUnknownProjectAndAnUnknownField(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	for payload, want := range map[string]struct {
		status int
		code   string
		field  string
	}{
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":0,"max_size":"M","kinds":["code"]}`, project.ID):                     {http.StatusBadRequest, "invalid", "max_items"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":31,"max_size":"M","kinds":["code"]}`, project.ID):                    {http.StatusBadRequest, "invalid", "max_items"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"M","kinds":["code"],"hold_seconds":-1}`, project.ID):   {http.StatusBadRequest, "invalid", "hold_seconds"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"M","kinds":["code"],"hold_seconds":3601}`, project.ID): {http.StatusBadRequest, "invalid", "hold_seconds"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"XL","kinds":["code"]}`, project.ID):                    {http.StatusBadRequest, "invalid", "max_size"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"M","kinds":[]}`, project.ID):                           {http.StatusBadRequest, "invalid", "kinds"},
		fmt.Sprintf(`{"project_id":%q,"on":true,"max_items":4,"max_size":"M","kinds":["code"],"x":1}`, project.ID):               {http.StatusBadRequest, "invalid", ""},
		`{"project_id":"5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99","on":true,"max_items":4,"max_size":"M","kinds":["code"]}`:          {http.StatusNotFound, "not_found", ""},
	} {
		resp := h.send(t, "project.set_auto_approval", payload)
		require.Equal(t, want.status, resp.StatusCode, payload)
		body := decode[struct {
			Error struct {
				Code  string `json:"code"`
				Field string `json:"field"`
			} `json:"error"`
		}](t, resp)
		require.Equal(t, want.code, body.Error.Code, payload)
		require.Equal(t, want.field, body.Error.Field, payload)
	}
	require.Equal(t, defaultAutoShape, h.autoBoard(t)[0].AutoApproval)
}

func TestSetAutoApproval_TurningTheSwitchOffAnswersHowManyHoldsItEnded(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	held := h.savedGoal(t, project.ID, proposeTwoSteps, checkWith(qualifyingFor()))
	type answer struct {
		autoProjectShape
		EndedHolds int `json:"ended_holds"`
	}
	off := fmt.Sprintf(`{"project_id":%q,"on":false,"max_items":4,"max_size":"M","kinds":["code"]}`, project.ID)

	first := h.send(t, "project.set_auto_approval", off)
	again := h.send(t, "project.set_auto_approval", off)

	require.Equal(t, http.StatusOK, first.StatusCode)
	ended := decode[commandResult[answer]](t, first).Result
	require.Equal(t, 1, ended.EndedHolds)
	require.False(t, ended.AutoApproval.On, "the project's fields sit beside ended_holds")
	require.Zero(t, decode[commandResult[answer]](t, again).Result.EndedHolds)
	require.Nil(t, h.autoGoal(t, held.ID().String()).AutoApproval.HeldUntil)
}

func TestStopAutoApproval_AHeldPlanShowsItsDeadlineAndStopEndsItOnceAndTwoStopsAreOneOutcome(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	held := h.savedGoal(t, project.ID, proposeTwoSteps, checkWith(qualifyingFor()))

	shown := h.autoGoal(t, held.ID().String())
	require.NotNil(t, shown.AutoApproval.HeldUntil)
	require.Equal(t, "2026-11-30T15:00:30Z", *shown.AutoApproval.HeldUntil)
	require.True(t, shown.AutoApproval.Checked)
	board := h.autoBoard(t)
	require.NotNil(t, board[0].LastCheck)
	require.True(t, board[0].LastCheck.Qualified)
	require.True(t, board[0].LastCheck.Held)
	require.Equal(t, held.ID().String(), board[0].LastCheck.GoalID)
	require.Equal(t, "proposed", board[0].LastCheck.State)

	first := h.goalCommand(t, "goal.stop_auto_approval", held.ID().String())
	second := h.goalCommand(t, "goal.stop_auto_approval", held.ID().String())

	require.Equal(t, http.StatusOK, first.StatusCode)
	require.Equal(t, http.StatusOK, second.StatusCode)
	require.Nil(t, decode[commandResult[autoGoalShape]](t, first).Result.AutoApproval.HeldUntil)
	require.Nil(t, h.autoGoal(t, held.ID().String()).AutoApproval.HeldUntil)
	require.Equal(t, "proposed", h.autoGoal(t, held.ID().String()).State)
	history, err := h.store.GoalHistory(t.Context(), held.ID(), 0, 100)
	require.NoError(t, err)
	stops := slices.DeleteFunc(history, func(e feed.Entry) bool { return e.Event.EventName() != "goal.auto_approval_stopped" })
	require.Len(t, stops, 1)
}

func TestStopAutoApproval_AGoalThatIsAlreadyRunningIsAConflictAndAnUnknownOneIsNotFound(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)

	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.stop_auto_approval", running.ID), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.goalCommand(t, "goal.stop_auto_approval", unknownGoal), http.StatusNotFound))
}

func TestGoalSnapshot_AnAutomaticApprovalNamesTheEngineAndCarriesTheAuditLine(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	host, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	approved := h.savedGoal(t, project.ID, proposeTwoSteps, checkWith(qualifyingFor()), func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.ApproveHeld([]domain.TaskID{"7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"}, host, holdStart.Add(domain.DefaultAutoApproval().Hold()))
	})

	shown := h.autoGoal(t, approved.ID().String())

	require.Equal(t, "engine", shown.AutoApproval.ApprovedBy)
	require.Equal(t, "Approved automatically by Erlich: 2 items, sizes S M, rule: project auto-approval", shown.AutoApproval.Note)
	require.Nil(t, shown.AutoApproval.HeldUntil)
	require.Equal(t, "engine", h.autoBoard(t)[0].LastCheck.ApprovedBy)
}

func TestCapabilities_NameTheAutoApprovalCommands(t *testing.T) {
	h := start(t)

	got := decode[struct {
		Capabilities []string `json:"capabilities"`
	}](t, h.do(t, http.MethodGet, "/api/v1/hello", "", nil)).Capabilities

	require.Contains(t, got, "project.set_auto_approval")
	require.Contains(t, got, "goal.stop_auto_approval")
}
