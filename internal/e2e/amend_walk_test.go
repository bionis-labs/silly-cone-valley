package e2e_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
)

const faqItem = `{"key":"faq","title":"Write the FAQ","objective":"Answer the common questions.","criteria":["The FAQ exists."],"kind":"code","role":"builder","size":"S","depends_on":["alpha"],"review":"light","review_reason":"A small addition."}`

func TestAmendWalk_TheOwnerAddsATaskAndDropsOneThatHasNotStartedAndTheGoalStillReachesReadyToShip(t *testing.T) {
	t.Parallel()
	w := newHostWorld(t, "hostplan")
	a := serveAPI(t, w)
	submitted := w.submitGoal(t)
	w.awaitGoal(t, submitted.ID, "proposed")
	a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, submitted.ID))
	running := a.awaitGoal(submitted.ID, "running")
	require.Len(t, running.Goal.Tasks, 5)

	a.ok("goal.amend", fmt.Sprintf(`{"goal_id":%q,"reason":"Docs wait for a later goal; a FAQ is needed now","add":[%s],"drop":["docs"]}`, submitted.ID, faqItem))

	page := a.goalPage(submitted.ID)
	keys := func() (planned, tasks []string) {
		for _, item := range page.Goal.Plan.Items {
			planned = append(planned, item.Key)
		}
		for _, tk := range page.Goal.Tasks {
			tasks = append(tasks, tk.Key)
		}
		return planned, tasks
	}
	planned, tasks := keys()
	require.Equal(t, []string{"alpha", "beta", "gamma", "delta", "docs", "faq"}, planned, "the dropped item stays in the plan, the new one is last")
	require.Equal(t, planned, tasks, "every plan item still has its task")
	require.Equal(t, 6, page.Goal.Total)
	for _, tk := range page.Goal.Tasks {
		if tk.Key == "docs" {
			require.Equal(t, "cancelled", tk.State)
		}
	}
	f := w.floorOf(w.goalView(t, submitted.ID))
	f.awaitLive(t, "alpha")
	f.awaitLive(t, "beta")
	f.awaitLive(t, "gamma")
	f.deliver(t, "alpha", "alpha.txt")
	f.deliver(t, "beta", "beta.txt")
	f.deliver(t, "gamma", "gamma.txt")
	f.awaitState(t, "alpha", "done")
	f.awaitState(t, "faq", "ready")
	f.deliver(t, "faq", "faq.txt")
	f.awaitState(t, "faq", "done")
	f.awaitState(t, "beta", "done")
	f.awaitState(t, "gamma", "done")
	f.deliver(t, "delta", "delta.txt")
	f.awaitState(t, "delta", "done")
	ready := a.awaitGoal(submitted.ID, "ready_to_ship")
	require.Equal(t, "cancelled", stateOf(ready, "docs"))
	require.Equal(t, "done", stateOf(ready, "faq"))
	require.Equal(t, 1, count(f.history(t), "task.started", "faq"), "faq was started exactly once")
	require.Zero(t, count(f.history(t), "task.started", "docs"), "the dropped task never started")
	history, err := w.store.GoalHistory(t.Context(), domain.GoalID(submitted.ID), 0, 1000)
	require.NoError(t, err)
	var names []string
	for _, e := range history {
		names = append(names, e.Event.EventName())
	}
	require.True(t, slices.Contains(names, "goal.amended"), names)
}

func stateOf(page apiGoalPage, key string) string {
	for _, tk := range page.Tasks {
		if tk.Key == key {
			return tk.State
		}
	}
	return ""
}

func TestAmendWalk_AChangeFromTheHostIsHeldThenAppliedByTheEngineAfterTheHoldWithoutTheOwner(t *testing.T) {
	t.Parallel()
	w := newHoldWorld(t)
	first := w.proposed(t, "[small] First goal of the project")
	_, err := w.b.Goal.Approve(t.Context(), first.ID)
	require.NoError(t, err)
	w.tasksStart(t, w.goalView(t, first.ID))
	before := w.goalView(t, first.ID)
	anchor := before.Plan.Items[0].Key

	held, err := w.b.Goal.ProposeAmendment(t.Context(), first.ID, domain.AmendmentInput{
		Reason: "A follow-up task is needed", Brief: before.Brief + "\nAnd a follow-up.",
		Add: []domain.PlanItemInput{{
			Key: "followup", Kind: "code", Role: "builder", Size: "S", DependsOn: []string{anchor},
			Review:   domain.ReviewChoiceInput{Level: "light", Reason: "A small change."},
			Contract: domain.ContractInput{Title: "Follow up", Objective: "Finish what was left.", Criteria: []string{"It is done."}},
		}},
	})
	require.NoError(t, err)
	require.False(t, held.Auto.HeldUntil.IsZero(), "a small change qualifies for the hold")
	require.NotNil(t, held.Amendment)
	require.Len(t, held.Tasks, len(before.Tasks), "nothing changes during the hold")

	w.clock.Advance(30 * time.Second)

	eventually.Until(t, func() bool { return len(w.goalView(t, first.ID).Tasks) == len(before.Tasks)+1 }, time.Minute, 50*time.Millisecond, "the engine applies the change when the hold ends")
	after := w.goalView(t, first.ID)
	require.Nil(t, after.Amendment)
	require.Contains(t, after.Brief, "And a follow-up.")
	require.Equal(t, "followup", after.Plan.Items[len(after.Plan.Items)-1].Key)
	require.Contains(t, w.eventNames(t, first.ID), "goal.amended")
	w.cancel(t, first.ID)
}
