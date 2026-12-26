package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const addCommand = `{"goal_id":%q,"reason":"A rollout step.","brief":"Add a /version endpoint, then roll it out.","add":[{"key":"c","title":"Roll it out","objective":"Ship it.","criteria":["It is live."],"role":"builder","size":"S","depends_on":["b"],"review":"light","review_reason":"A small change."}]}`

func (h *harness) holdAmendment(t *testing.T, id string, in domain.AmendmentInput) {
	t.Helper()
	goalID, err := domain.ParseGoalID(id)
	require.NoError(t, err)
	_, err = h.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		a, err := domain.ParseAmendment(g.Plan(), map[domain.PlanKey]domain.TaskState{"a": domain.TaskStateReady, "b": domain.TaskStateReady}, in)
		require.NoError(t, err)
		return g.ProposeAmendment(a, domain.AutoApprovalVerdict{}, time.Now())
	})
	require.NoError(t, err)
}

func TestGoalAmend_TheOwnerAddsATaskAndChangesTheBriefOfARunningGoal(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)

	resp := h.send(t, "goal.amend", fmt.Sprintf(addCommand, running.ID))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	view := decode[commandResult[goalShape]](t, resp).Result
	require.Equal(t, "Add a /version endpoint, then roll it out.", view.Brief)
	require.Equal(t, "running", view.State)
	require.Len(t, view.Plan.Items, 3)
	require.Equal(t, 3, view.Total)
	require.Equal(t, []string{"b"}, view.Plan.Items[2].DependsOnKeys)
	detail := h.goalDetail(t, running.ID)
	require.Equal(t, "c", detail.Tasks[2].Key)
	require.Len(t, detail.Tasks[2].Deps, 1)
}

func TestGoalAmend_TheOwnerDropsATaskThatHasNotStarted(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)

	resp := h.send(t, "goal.amend", fmt.Sprintf(`{"goal_id":%q,"reason":"Not needed.","drop":["b"]}`, running.ID))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	view := decode[commandResult[goalShape]](t, resp).Result
	require.Equal(t, 1, view.Cancelled)
	require.Equal(t, "cancelled", view.Tasks[1].State)
}

func TestGoalAmend_RefusesWhatCannotBeAmended(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	proposed := h.savedGoal(t, project.ID, proposeTwoSteps)

	require.Equal(t, "conflict", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(addCommand, proposed.ID())), http.StatusConflict))
	require.Equal(t, "not_found", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(addCommand, unknownGoal)), http.StatusNotFound))
	require.Equal(t, "invalid", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(`{"goal_id":%q,"reason":"Nothing."}`, running.ID)), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(`{"goal_id":%q,"reason":"Dropping a.","drop":["a"]}`, running.ID)), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(`{"goal_id":%q,"drop":["b"]}`, running.ID)), http.StatusBadRequest))
	require.Equal(t, "invalid", h.code(t, h.send(t, "goal.amend", fmt.Sprintf(`{"goal_id":%q,"reason":"x","drop":["b"],"extra":1}`, running.ID)), http.StatusBadRequest))
	require.Len(t, h.goalDetail(t, running.ID).Goal.Plan.Items, 2, "a refused amendment changes nothing")
}

func TestGoalAmend_AWaitingAmendmentIsShownAndTheOwnerApprovesIt(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	h.holdAmendment(t, running.ID, domain.AmendmentInput{Reason: "A rollout step.", Brief: "Wider brief.", Drop: []string{"b"}})

	shown := h.goalDetail(t, running.ID).Goal
	require.NotNil(t, shown.Amendment)
	require.Equal(t, "A rollout step.", shown.Amendment.Reason)
	require.Equal(t, "Wider brief.", shown.Amendment.Brief)
	require.Equal(t, "b", shown.Amendment.Dropped[0].Key)
	require.Equal(t, "Task b", shown.Amendment.Dropped[0].Title)

	approved := h.goalResult(t, "goal.approve_amendment", running.ID)

	require.Nil(t, approved.Amendment)
	require.Equal(t, 1, approved.Cancelled)
	require.Equal(t, "conflict", h.code(t, h.goalCommand(t, "goal.approve_amendment", running.ID), http.StatusConflict))
}

func TestGoalAmend_TheOwnerRejectsAWaitingAmendmentWithANote(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	h.holdAmendment(t, running.ID, domain.AmendmentInput{Reason: "A rollout step.", Drop: []string{"b"}})

	resp := h.send(t, "goal.reject_amendment", fmt.Sprintf(`{"goal_id":%q,"note":"Keep b."}`, running.ID))

	require.Equal(t, http.StatusOK, resp.StatusCode)
	view := decode[commandResult[goalShape]](t, resp).Result
	require.Nil(t, view.Amendment)
	require.Equal(t, 0, view.Cancelled)
	require.Equal(t, "conflict", h.code(t, h.send(t, "goal.reject_amendment", fmt.Sprintf(`{"goal_id":%q}`, running.ID)), http.StatusConflict))
}

func TestCommands_ARefusalSaysWhyInItsOwnWords(t *testing.T) {
	h := start(t)
	h.login(t)
	project := h.addProject(t)
	running := h.runningGoal(t, project.ID)
	proposed := h.savedGoal(t, project.ID, proposeTwoSteps)
	goal := func(id any) string { return fmt.Sprintf(`{"goal_id":%q}`, id) }

	_, nothingWaits, _ := h.refusal(t, "goal.approve_amendment", goal(running.ID), http.StatusConflict)
	_, tooSoon, _ := h.refusal(t, "goal.amend", fmt.Sprintf(addCommand, proposed.ID()), http.StatusConflict)

	require.Equal(t, "this goal has no amendment waiting to be decided", nothingWaits)
	require.Contains(t, tooSoon, "goal cannot be amended")
	require.NotContains(t, tooSoon, "reload")
}
