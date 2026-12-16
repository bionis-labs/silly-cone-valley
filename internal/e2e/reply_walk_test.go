package e2e_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const (
	questionBrief = "[question] Which setting sets the rate limiter's threshold, and does anything need to change?"
	replyTool     = "mcp__scv__goal_reply"
)

func (w *taskWorld) askQuestion(t *testing.T) goal.GoalView {
	t.Helper()
	view, err := w.b.Goal.Submit(t.Context(), w.project, questionBrief)
	require.NoError(t, err)
	eventually.Until(t, func() bool { return w.goalView(t, view.ID).Answered }, time.Minute, 50*time.Millisecond, "the host answers the goal")
	return w.goalView(t, view.ID)
}

func TestReplyWalk_TheHostAnswersAQuestionGoalWithGoalReplyAndTheOwnerClosesItWithNoPlanAndNoTask(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")

	answered := w.askQuestion(t)
	host := w.onlyHostRun(t)

	require.Equal(t, "planning", answered.State, "an answered goal waits for the owner")
	require.Empty(t, answered.Problem)
	require.Contains(t, answered.Answer, "**no code needs to change**")
	require.Empty(t, answered.Plan.Items)
	require.Contains(t, host.tools, replyTool, "the gateway gives the host goal_reply")
	require.Contains(t, host.requested, replyTool)
	require.NotContains(t, host.requested, planTool)

	closed, err := w.b.Goal.Cancel(t.Context(), answered.ID)
	require.NoError(t, err)

	require.Equal(t, "cancelled", closed.State)
	require.Equal(t, answered.Answer, closed.Answer, "a closed goal keeps its answer")
	require.Empty(t, closed.Tasks)
	require.Len(t, w.hostRecords(t), 1, "closing an answered goal starts no run")
}

func TestReplyWalk_TheOwnerReadsTheAnswerAndAsksForAPlanSoTheHostPlansTheSameGoalOnASecondRun(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	answered := w.askQuestion(t)
	w.onlyHostRun(t)

	_, err := w.b.Goal.Replan(t.Context(), answered.ID)
	require.NoError(t, err)
	proposed := w.awaitGoal(t, answered.ID, "proposed")

	require.Len(t, proposed.Plan.Items, 5)
	require.False(t, proposed.Answered, "a goal the owner asked to plan is no longer an answer that waits")
	require.Equal(t, answered.Answer, proposed.Answer, "the answer stays on the goal")
	eventually.Until(t, func() bool {
		records := w.hostRecords(t)
		return len(records) == 2 && records[0].state == "ended" && records[1].state == "ended"
	}, time.Minute, 50*time.Millisecond, "the second host run ends")
	records := w.hostRecords(t)
	second := records[slices.IndexFunc(records, func(r hostRecord) bool { return slices.Contains(r.requested, planTool) })]
	require.NotContains(t, second.requested, replyTool)
	require.True(t, slices.ContainsFunc(second.owner, func(text string) bool {
		return strings.Contains(text, "The owner read your answer and wants a plan.")
	}), "the second run is told the owner asked for a plan")
	require.False(t, slices.ContainsFunc(second.owner, func(text string) bool { return strings.Contains(text, "goal_reply") }),
		"the second run is not offered goal_reply")
}
