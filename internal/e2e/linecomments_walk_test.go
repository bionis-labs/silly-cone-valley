package e2e_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

func commentParams(taskID, commit, path string) string {
	return fmt.Sprintf(`{"task_id":%q,"commit":%q,"comments":[{"path":%q,"side":"new","line":1,"quote":"done","text":"Say what was done"}]}`, taskID, commit, path)
}

func TestLineCommentsWalk_AVerifiedTaskComesBackWithTheCommentsInItsPromptAndIsApprovedAfter(t *testing.T) {
	t.Parallel()
	w := newReviewWorld(t, "reviewapprove")
	a := serveAPI(t, w)
	first := w.submitWork(t)
	verified := w.await(t, "verified")

	a.ok("task.comment", commentParams(w.task.ID, verified.Commit, "result.txt"))

	eventually.Until(t, func() bool {
		now := w.state(t)
		return now.State == "active" && now.Run != ""
	}, time.Minute, 50*time.Millisecond, "the builder starts again")
	again := w.state(t)
	var prompt string
	eventually.Until(t, func() bool {
		if _, err := w.b.Run.Detail(t.Context(), again.Run, 0, 1); err != nil {
			return false
		}
		texts, _ := w.runTexts(t, again.Run)
		prompt = strings.Join(texts, "\n")
		return strings.Contains(prompt, "The owner read your change and wrote these comments.")
	}, time.Minute, 50*time.Millisecond, "the builder is told the comments")
	require.Contains(t, prompt, `"result.txt" line 1`)
	require.Contains(t, prompt, "Say what was done")
	require.NotEqual(t, first.Attempts, again.Attempts)

	w.commit(t, "answered.txt")
	require.NoError(t, w.b.Run.Send(t.Context(), again.Run, submitMet))
	answered := w.await(t, "verified")
	require.NotEqual(t, verified.Commit, answered.Commit)
	require.Len(t, w.reviewerRuns(t), 2)
	seen := 0
	for _, reviewer := range w.reviewerRuns(t) {
		if texts, _ := w.runTexts(t, reviewer.ID); hasText(texts, "Say what was done") {
			seen++
		}
	}
	require.Equal(t, 1, seen, "only the review after the comments reads them")
	a.ok("task.approve", fmt.Sprintf(`{"task_id":%q,"stage":"pushed"}`, w.task.ID))
	w.await(t, "done")
}

func TestLineCommentsWalk_CommentsOnAFinishedTaskOfARunningGoalAreAnsweredByOneMoreTask(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	submitted := w.submitGoal(t)
	w.awaitGoal(t, submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	a.awaitGoal(submitted.ID, "running")
	f := w.floorOf(w.goalView(t, submitted.ID))
	f.deliver(t, "alpha", "alpha.txt")
	done := f.awaitState(t, "alpha", "done")

	a.ok("task.comment", commentParams(done.ID, done.Commit, "alpha.txt"))

	view := w.goalView(t, submitted.ID)
	require.Len(t, view.Tasks, 6)
	added := view.Tasks[5].Key
	f = w.floorOf(view)
	f.deliver(t, added, "answer.txt")
	f.awaitState(t, added, "done")
}
