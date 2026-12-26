package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const taskUID3 = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"

func newTaskIDs(t *testing.T, texts ...string) []domain.TaskID {
	t.Helper()
	ids := make([]domain.TaskID, len(texts))
	for i, text := range texts {
		id, err := domain.ParseTaskID(text)
		require.NoError(t, err)
		ids[i] = id
	}
	return ids
}

func addWarmUp(t *testing.T, g domain.Goal) domain.Amendment {
	t.Helper()
	return amendmentOf(t, g.Plan(), openStates, domain.AmendmentInput{Reason: "A warm-up.", Add: []domain.PlanItemInput{planItem("warm", "api")}})
}

func TestGoal_AnOwnerAmendmentAddsTheTasksAndTheItemsTogether(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)

	amended, events, err := g.Amend(addWarmUp(t, g), newTaskIDs(t, taskUID3), at)

	require.NoError(t, err)
	require.Len(t, amended.Tasks(), 3)
	require.Len(t, amended.Plan().Items(), 3)
	require.Equal(t, "warm", amended.PlannedTasks()[2].Key.String())
	require.Equal(t, taskUID3, amended.PlannedTasks()[2].ID.String())
	require.Equal(t, []domain.Event{domain.GoalAmended{
		GoalScope: domain.GoalScope{GoalID: g.ID()}, Amendment: addWarmUp(t, g).Input(), TaskIDs: newTaskIDs(t, taskUID3), By: domain.ApprovedByOwner, At: at,
	}}, events)
	_, err = domain.RestoreGoal(amended.Snapshot())
	require.NoError(t, err)
}

func TestGoal_AddingTasksToAGoalThatIsReadyToShipReopensIt(t *testing.T) {
	g := goalIn(t, domain.GoalStateReadyToShip)

	amended, _, err := g.Amend(addWarmUp(t, g), newTaskIDs(t, taskUID3), at)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateRunning, amended.State())
}

func TestGoal_DroppingTasksOfAGoalThatIsReadyToShipKeepsItReady(t *testing.T) {
	g := goalIn(t, domain.GoalStateReadyToShip)
	drop := amendmentOf(t, g.Plan(), map[domain.PlanKey]domain.TaskState{"api": domain.TaskStateDone, "docs": domain.TaskStateDone}, domain.AmendmentInput{Reason: "Brief only.", Brief: "Sharper brief."})

	amended, _, err := g.Amend(drop, nil, at)

	require.NoError(t, err)
	require.Equal(t, domain.GoalStateReadyToShip, amended.State())
	require.Equal(t, "Sharper brief.", amended.Brief().String())
}

func TestGoal_OnlyARunningOrReadyGoalCanBeAmended(t *testing.T) {
	running := goalIn(t, domain.GoalStateRunning)
	a := addWarmUp(t, running)
	for _, state := range allGoalStates {
		g := goalIn(t, state)
		_, _, err := g.Amend(a, newTaskIDs(t, taskUID3), at)
		_, _, proposed := g.ProposeAmendment(a, qualifying(), at)

		if state == domain.GoalStateRunning || state == domain.GoalStateReadyToShip {
			require.NoError(t, err, state)
			require.NoError(t, proposed, state)
			continue
		}
		require.ErrorIs(t, err, domain.ErrConflict, state)
		require.ErrorIs(t, proposed, domain.ErrConflict, state)
	}
}

func TestGoal_AnAmendmentNeedsOneNewTaskIDForEachAddedItem(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	a := addWarmUp(t, g)

	for name, ids := range map[string][]domain.TaskID{
		"none": nil, "too many": newTaskIDs(t, taskUID3, "6a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"), "a known id": goalTaskIDs(t)[:1], "an empty id": {""},
	} {
		_, _, err := g.Amend(a, ids, at)
		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestGoal_AProposedAmendmentWaitsForTheOwnerWhenTheRuleRefusesIt(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	a := addWarmUp(t, g)

	proposed, events, err := g.ProposeAmendment(a, refused(), at)

	require.NoError(t, err)
	pending, waiting := proposed.Amendment()
	require.True(t, waiting)
	require.Equal(t, a, pending)
	require.False(t, proposed.Held())
	require.True(t, proposed.AutoApprovalCheck().Checked())
	require.Len(t, proposed.Tasks(), 2)
	require.Equal(t, []domain.Event{domain.GoalAmendmentProposed{GoalScope: domain.GoalScope{GoalID: g.ID()}, Amendment: a.Input(), At: at}}, events)
	_, err = domain.RestoreGoal(proposed.Snapshot())
	require.NoError(t, err)
}

func TestGoal_AProposedAmendmentThatQualifiesIsHeldAndTheOwnerCanStopTheHold(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)

	proposed, events, err := g.ProposeAmendment(addWarmUp(t, g), qualifying(), at)

	require.NoError(t, err)
	require.True(t, proposed.Held())
	require.Equal(t, at.Add(30*time.Second), proposed.HeldUntil())
	require.Len(t, events, 2)
	_, err = domain.RestoreGoal(proposed.Snapshot())
	require.NoError(t, err)

	stopped, stopEvents, err := proposed.StopHold(at)

	require.NoError(t, err)
	require.False(t, stopped.Held())
	require.Len(t, stopEvents, 1)
	_, waiting := stopped.Amendment()
	require.True(t, waiting)
}

func TestGoal_OneAmendmentWaitsAtATime(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	proposed, _, err := g.ProposeAmendment(addWarmUp(t, g), refused(), at)
	require.NoError(t, err)

	_, _, err = proposed.ProposeAmendment(addWarmUp(t, g), refused(), at)
	require.ErrorIs(t, err, domain.ErrConflict)

}

func TestGoal_TheOwnersOwnChangeAppliesWhileTheHostsWaits(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	proposed, _, err := g.ProposeAmendment(addWarmUp(t, g), qualifying(), at)
	require.NoError(t, err)
	mine := amendmentOf(t, g.Plan(), openStates, domain.AmendmentInput{Reason: "Mine.", Add: []domain.PlanItemInput{planItem("mine")}})

	amended, events, err := proposed.Amend(mine, newTaskIDs(t, taskUID3), at)

	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Len(t, amended.Plan().Items(), 3)
	waiting, found := amended.Amendment()
	require.True(t, found)
	require.Equal(t, "A warm-up.", waiting.Reason())
	require.Equal(t, proposed.HeldUntil(), amended.HeldUntil())
	restored, err := domain.RestoreGoal(amended.Snapshot())
	require.NoError(t, err)
	require.Equal(t, amended, restored)

	_, _, err = proposed.Amend(addWarmUp(t, g), newTaskIDs(t, taskUID3), at)
	require.ErrorContains(t, err, "already used by a task of the change that waits")
}

func TestGoal_AHeldAmendmentIsApprovedAfterItsHoldByTheEngine(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	held, _, err := g.ProposeAmendment(addWarmUp(t, g), qualifying(), at)
	require.NoError(t, err)

	_, _, err = held.ApproveHeldAmendment(newTaskIDs(t, taskUID3), erlich(t), at.Add(29*time.Second))
	require.ErrorIs(t, err, domain.ErrConflict)

	amended, events, err := held.ApproveHeldAmendment(newTaskIDs(t, taskUID3), erlich(t), at.Add(30*time.Second))

	require.NoError(t, err)
	require.Len(t, amended.Tasks(), 3)
	require.False(t, amended.Held())
	_, waiting := amended.Amendment()
	require.False(t, waiting)
	approved := events[0].(domain.GoalAmended)
	require.Equal(t, domain.ApprovedByEngine, approved.By)
	require.Contains(t, approved.Note, "Erlich")
}

func TestGoal_AnAmendmentThatIsNotHeldCannotBeApprovedByTheEngine(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	waiting, _, err := g.ProposeAmendment(addWarmUp(t, g), refused(), at)
	require.NoError(t, err)

	_, _, err = waiting.ApproveHeldAmendment(newTaskIDs(t, taskUID3), erlich(t), at.Add(time.Hour))

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestGoal_TheOwnerApprovesOrRejectsAWaitingAmendment(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	waiting, _, err := g.ProposeAmendment(addWarmUp(t, g), refused(), at)
	require.NoError(t, err)

	approved, events, err := waiting.ApproveAmendment(newTaskIDs(t, taskUID3), at)
	require.NoError(t, err)
	require.Len(t, approved.Tasks(), 3)
	require.Equal(t, domain.ApprovedByOwner, events[0].(domain.GoalAmended).By)

	rejected, events, err := waiting.RejectAmendment("  Not now.  ", at)
	require.NoError(t, err)
	require.Len(t, rejected.Tasks(), 2)
	_, pending := rejected.Amendment()
	require.False(t, pending)
	require.Equal(t, []domain.Event{domain.GoalAmendmentRejected{GoalScope: domain.GoalScope{GoalID: g.ID()}, Note: "Not now.", At: at}}, events)

	_, _, err = g.RejectAmendment("", at)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, _, err = g.ApproveAmendment(nil, at)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestGoal_AGoalWithAWaitingAmendmentDoesNotFinishAndCancellingEndsTheAmendment(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)
	waiting, _, err := g.ProposeAmendment(addWarmUp(t, g), refused(), at)
	require.NoError(t, err)

	_, _, err = waiting.Finish(allDone, at)
	require.ErrorIs(t, err, domain.ErrConflict)

	cancelled, _, err := waiting.Cancel(at)
	require.NoError(t, err)
	_, pending := cancelled.Amendment()
	require.False(t, pending)
}

func TestGoal_TheEventNamesOfAmendmentsAreStable(t *testing.T) {
	require.Equal(t, "goal.amendment_proposed", domain.GoalAmendmentProposed{}.EventName())
	require.Equal(t, "goal.amendment_rejected", domain.GoalAmendmentRejected{}.EventName())
	require.Equal(t, "goal.amended", domain.GoalAmended{}.EventName())
}

func TestGoal_TaskOfFindsTheTaskOfAPlanKey(t *testing.T) {
	g := goalIn(t, domain.GoalStateRunning)

	id, found := g.TaskOf("docs")
	require.True(t, found)
	require.Equal(t, goalTaskIDs(t)[1], id)

	_, found = g.TaskOf("ghost")
	require.False(t, found)
}
