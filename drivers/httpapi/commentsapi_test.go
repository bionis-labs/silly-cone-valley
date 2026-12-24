package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type commented struct {
	Outcome string `json:"outcome"`
	TaskID  string `json:"task_id"`
	GoalID  string `json:"goal_id"`
}

func commentOn(taskID, commit string, line int) string {
	return fmt.Sprintf(`{"task_id":%q,"commit":%q,"comments":[{"path":"internal/limit.go","side":"new","line":%d,"quote":"return nil","text":"Return the error"}]}`, taskID, commit, line)
}

func (h *harness) commentsTo(t *testing.T, taskID string) string {
	t.Helper()
	resp := h.do(t, http.MethodGet, "/api/v1/snapshot/task/"+taskID, "", nil)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[struct {
		Task struct {
			CommentsTo string `json:"comments_to"`
		} `json:"task"`
	}](t, resp).Task.CommentsTo
}

func (h *harness) sendComment(t *testing.T, params string) commented {
	t.Helper()
	resp := h.send(t, "task.comment", params)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return decode[commandResult[commented]](t, resp).Result
}

func (h *harness) markVerified(t *testing.T, id, commit string) {
	t.Helper()
	subject, err := domain.ParseSubject(commit, headTree)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(baseCommit)
	require.NoError(t, err)
	h.markTask(t, id, func(s *domain.TaskSnapshot) {
		s.State, s.Attempts, s.Persona, s.Pin = domain.TaskStateVerified, 1, "jared", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}})
		s.Delivery, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
		require.NoError(t, err)
		for i, c := range s.Contract.Criteria {
			s.Checklist = append(s.Checklist, domain.ChecklistEntry{Criterion: fmt.Sprintf("a%d", i+1), Met: true, Evidence: c})
		}
	})
}

func TestTaskComment_AVerifiedTaskGoesBackToItsBuilderOnce(t *testing.T) {
	h := start(t)
	h.login(t)
	created := h.createTask(t, h.addProject(t).ID)
	require.Empty(t, h.commentsTo(t, created.ID))
	h.markVerified(t, created.ID, commentedCommit)
	require.Equal(t, "task", h.commentsTo(t, created.ID))

	for name, c := range map[string]struct {
		params, code, want string
		status             int
	}{
		"older commit": {commentOn(created.ID, baseCommit, 1), "conflict", "older commit", http.StatusConflict},
		"no such line": {commentOn(created.ID, commentedCommit, 9), "conflict", `"internal/limit.go" line 9 is not in the changes`, http.StatusConflict},
		"no comments":  {fmt.Sprintf(`{"task_id":%q,"commit":%q,"comments":[]}`, created.ID, commentedCommit), "invalid", "send 1 to 20", http.StatusBadRequest},
	} {
		resp := h.send(t, "task.comment", c.params)
		require.Equal(t, c.status, resp.StatusCode, name)
		got := decode[failure](t, resp).Error
		require.Equal(t, c.code, got.Code, name)
		require.Contains(t, got.Message, c.want, name)
	}

	want := commented{Outcome: "task", TaskID: created.ID}
	require.Equal(t, want, h.sendComment(t, commentOn(created.ID, commentedCommit, 1)))
	require.Equal(t, want, h.sendComment(t, commentOn(created.ID, commentedCommit, 1)), "the same send again")

	id, err := domain.ParseTaskID(created.ID)
	require.NoError(t, err)
	history, err := h.store.TaskHistory(t.Context(), id, 0, 1000)
	require.NoError(t, err)
	sent := 0
	for _, e := range history {
		if e.Event.EventName() == "task.sent_back" {
			sent++
		}
	}
	require.Equal(t, 1, sent)
}

func TestTaskComment_AFinishedTaskOfARunningGoalBecomesOneMoreTaskOfIt(t *testing.T) {
	h := start(t)
	h.login(t)
	running := h.runningGoal(t, h.addProject(t).ID)
	first := running.Tasks[0].TaskID
	h.markDone(t, first, commentedCommit)
	require.Equal(t, "goal", h.commentsTo(t, first))

	got := h.sendComment(t, commentOn(first, commentedCommit, 1))

	require.Equal(t, "goal", got.Outcome)
	require.Equal(t, running.ID, got.GoalID)
	require.NotEqual(t, first, got.TaskID)
	require.Equal(t, got, h.sendComment(t, commentOn(first, commentedCommit, 1)), "the same send again")
	page := h.goalDetail(t, running.ID)
	require.Len(t, page.Tasks, 3)
	sent, err := domain.ParseTaskID(got.TaskID)
	require.NoError(t, err)
	stored, err := h.store.GetTask(t.Context(), sent)
	require.NoError(t, err)
	require.Equal(t, domain.ChosenByOwner, stored.Review().By())
	added := page.Goal.Plan.Items[2]
	require.Equal(t, got.TaskID, added.TaskID)
	require.Equal(t, "Answer the comments on Task a", added.Title)
	require.Len(t, added.Criteria, 1)
	require.Contains(t, added.Criteria[0], "Return the error")
	require.Equal(t, []string{"a"}, added.DependsOnKeys)
}

func TestTaskComment_AGoalReadyToShipRunsAgainAndItsOpenPushCardIsClosed(t *testing.T) {
	h := startConfirming(t)
	ready := h.readyGoal(t, h.addProject(t).ID)
	first := ready.Tasks[0].TaskID
	subject, err := domain.ParseSubject(commentedCommit, headTree)
	require.NoError(t, err)
	h.markTask(t, first, func(s *domain.TaskSnapshot) {
		s.Delivery, err = domain.NewDelivery([]domain.RootSubject{{Root: "repo", Subject: subject}})
		require.NoError(t, err)
	})
	h.park(t, "ship-1", fmt.Sprintf(`{"type":"goal.ship","payload":{"goal_id":%q}}`, ready.ID))

	got := h.sendComment(t, commentOn(first, commentedCommit, 1))

	require.Equal(t, "goal", got.Outcome)
	require.Equal(t, "running", h.goalDetail(t, ready.ID).Goal.State)
	require.Empty(t, h.confirmations(t).Open)
}

func TestTaskComment_AnOpenApprovalOfTheOldCommitIsClosed(t *testing.T) {
	h := startConfirming(t)
	created := h.createTask(t, h.addProject(t).ID)
	h.markVerified(t, created.ID, commentedCommit)
	h.park(t, "push-1", fmt.Sprintf(`{"type":"task.approve","payload":{"task_id":%q}}`, created.ID))
	require.Len(t, h.confirmations(t).Open, 1)

	h.sendComment(t, commentOn(created.ID, commentedCommit, 1))

	require.Empty(t, h.confirmations(t).Open)
}

func TestTaskComment_AGoalWithAChangeWaitingRefusesAndMakesNoTask(t *testing.T) {
	h := start(t)
	h.login(t)
	running := h.runningGoal(t, h.addProject(t).ID)
	first := running.Tasks[0].TaskID
	h.markDone(t, first, commentedCommit)
	id, err := domain.ParseGoalID(running.ID)
	require.NoError(t, err)
	_, err = h.floor.goals.ProposeAmendment(t.Context(), id.String(), domain.AmendmentInput{Reason: "One more step.", Add: []domain.PlanItemInput{{
		Key: "c", Role: "builder", Size: "S",
		Contract: domain.ContractInput{Title: "Task c", Objective: "do c", Criteria: []string{"c exists"}},
		Review:   domain.ReviewChoiceInput{Level: "light", Reason: "A small change."},
	}}})
	require.NoError(t, err)

	resp := h.send(t, "task.comment", commentOn(first, commentedCommit, 1))

	require.Equal(t, http.StatusConflict, resp.StatusCode)
	require.Contains(t, decode[failure](t, resp).Error.Message, "waits to be decided")
	require.Len(t, h.goalDetail(t, running.ID).Tasks, 2)
}
