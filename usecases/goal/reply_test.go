package goal_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

const theAnswer = "The endpoint would live in `cmd/main.go`; nothing needs building to know that."

func (r *rig) replies(answer string, then ...domain.PlanInput) chan error {
	refused := make(chan error, 4)
	r.runs.script = func(req goal.StartRun) {
		err := req.Agent.Reply(context.Background(), req.RunID, answer)
		if err == nil {
			return
		}
		refused <- err
		for _, plan := range then {
			if _, err := req.Agent.Propose(context.Background(), req.RunID, plan); err == nil {
				return
			}
		}
	}
	return refused
}

func (r *rig) awaitAnswer(t *testing.T, id string) domain.Goal {
	t.Helper()
	eventually.Until(t, func() bool { return r.goalState(t, id).Answered() }, 5*time.Second, 5*time.Millisecond, "the host should have answered the goal")
	r.svc.Wait()
	return r.goalState(t, id)
}

func TestReply_TheHostAnswersAGoalItKeepsPlanningWithTheAnswerNoProblemAndTheRunEnded(t *testing.T) {
	r := newRig(t)
	r.replies(theAnswer)

	view := r.submit(t)
	g := r.awaitAnswer(t, view.ID)

	require.Equal(t, domain.GoalStatePlanning, g.State())
	require.Equal(t, theAnswer, g.Answer())
	require.Empty(t, g.Problem(), "an answer is not a planning failure")
	started, stopped, closed := r.runs.snapshot()
	require.Len(t, started, 1)
	require.Contains(t, started[0].Prompt, "answer it with mcp__scv__goal_reply instead of a plan")
	require.Equal(t, []domain.RunID{started[0].RunID}, stopped)
	require.Equal(t, []domain.RunID{started[0].RunID}, closed)
	read, err := r.svc.Get(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, read.Answered)
	require.Equal(t, theAnswer, read.Answer)
	ran, err := r.svc.WhileNotPlanning(t.Context(), func() error { return nil })
	require.NoError(t, err)
	require.True(t, ran, "an answered goal waits for the owner, not for the host")
}

func TestReply_PlanItStartsANewHostRunThatIsToldTheOwnerWantsAPlanAndCannotAnswerAgain(t *testing.T) {
	r := newRig(t)
	refused := r.replies(theAnswer, validPlan())
	view := r.submit(t)
	r.awaitAnswer(t, view.ID)

	_, err := r.svc.Replan(t.Context(), view.ID)
	require.NoError(t, err)
	g := r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	require.Equal(t, theAnswer, g.Answer(), "the answer stays on the goal")
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 2)
	require.Contains(t, started[1].Prompt, "The owner read your answer and wants a plan.")
	require.NotContains(t, started[1].Prompt, "goal_reply")
	err = <-refused
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "the owner read your answer and asked for a plan")
	require.ErrorContains(t, err, "You have 2 tries left.")
}

func TestReply_AnAnsweredGoalCanBeClosed(t *testing.T) {
	r := newRig(t)
	r.replies(theAnswer)
	view := r.submit(t)
	r.awaitAnswer(t, view.ID)

	closed, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", closed.State)
	require.Equal(t, theAnswer, closed.Answer)
	require.True(t, closed.Answered, "the owner closed it on the answer")
}

func TestReply_AnAnsweredGoalIsNotPlannedAgainWhenTheEngineStarts(t *testing.T) {
	r := newRig(t)
	r.replies(theAnswer)
	view := r.submit(t)
	r.awaitAnswer(t, view.ID)

	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1)
	require.True(t, r.goalState(t, view.ID).Answered())
}

func TestReply_AnAnswerThatBreaksTheRulesCostsATryAndTheHostCanStillPlan(t *testing.T) {
	r := newRig(t)
	refused := r.replies("   ", validPlan())

	view := r.submit(t)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)

	err := <-refused
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "You have 2 tries left.")
}

func TestReply_PlanItWhileTheAnsweringRunIsStillStoppingWaitsForItAndRecordsNoFailure(t *testing.T) {
	r := newRig(t)
	r.replies(theAnswer, validPlan())
	release := make(chan struct{})
	r.runs.stopping = release
	view := r.submit(t)
	eventually.Until(t, func() bool { return r.goalState(t, view.ID).Answered() }, 5*time.Second, 5*time.Millisecond, "the host should have answered the goal")

	_, err := r.svc.Replan(t.Context(), view.ID)
	require.NoError(t, err, "the owner may ask for a plan while the answering run stops")
	started, _, _ := r.runs.snapshot()
	require.Len(t, started, 1, "the second run waits for the first to stop")
	close(release)
	g := r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	require.Empty(t, g.Problem())
	entries, err := r.store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		if _, ok := domain.GoalOf(e.Event); ok {
			names = append(names, e.Event.EventName())
		}
	}
	require.Equal(t, []string{"goal.submitted", "goal.replied", "goal.replanning", "goal.plan_proposed"}, names)
}
