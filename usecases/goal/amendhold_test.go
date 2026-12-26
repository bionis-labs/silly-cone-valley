package goal_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func addStep(key string) domain.AmendmentInput {
	return domain.AmendmentInput{Reason: "One more step.", Add: []domain.PlanItemInput{newItem(key, "c")}}
}

func TestAmend_AGoalBeingPushedIsNotAmendedAndNoTaskIsMade(t *testing.T) {
	r := newAmendRig(t)
	ships := &fakeShips{held: map[domain.GoalID]bool{}, refused: true}
	r.svc.WithShips(ships)
	before := len(r.goalTasks(t, r.goalID))

	_, err := r.svc.Amend(t.Context(), r.goalID, addStep("d"))

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "being pushed right now")
	require.Len(t, r.goalTasks(t, r.goalID), before)
	ships.refused = false
	_, err = r.svc.Amend(t.Context(), r.goalID, addStep("d"))
	require.NoError(t, err)
	require.Equal(t, 1, ships.holds)
	require.Empty(t, ships.held)
}

func TestAmend_TheOwnersChangeAppliesWhileTheHostsWaitsAndBothEndUpInTheGoal(t *testing.T) {
	r := newAmendRig(t)
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, addStep("d"))
	require.NoError(t, err)
	before := len(r.goalTasks(t, r.goalID))

	mine, err := r.svc.Amend(t.Context(), r.goalID, addStep("e"))
	require.NoError(t, err)
	require.NotNil(t, mine.Amendment)
	require.Len(t, r.goalTasks(t, r.goalID), before+1)

	both, err := r.svc.ApproveAmendment(t.Context(), r.goalID)
	require.NoError(t, err)
	require.Nil(t, both.Amendment)
	require.Len(t, r.goalTasks(t, r.goalID), before+2)
}

func TestApproveAmendment_ATaskThatWouldWaitForOneTheOwnerDroppedMeanwhileIsRefusedWithAReason(t *testing.T) {
	r := newAmendRig(t)
	_, err := r.svc.ProposeAmendment(t.Context(), r.goalID, addStep("d"))
	require.NoError(t, err)
	_, err = r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"c"}})
	require.NoError(t, err)
	before := len(r.goalTasks(t, r.goalID))

	_, err = r.svc.ApproveAmendment(t.Context(), r.goalID)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, `would wait for "c", which is dropped`)
	require.Len(t, r.goalTasks(t, r.goalID), before)
}

func TestAmend_ATaskLeftCancelledByACrashIsNotReusedWhenTheSameChangeIsSentAgain(t *testing.T) {
	r := newAmendRig(t)
	both := domain.AmendmentInput{Reason: "Two steps.", Add: []domain.PlanItemInput{newItem("d", "c"), newItem("e", "d")}}
	r.store.mu.Lock()
	r.store.failAfter = r.store.saves + 1
	r.store.mu.Unlock()
	_, err := r.svc.Amend(t.Context(), r.goalID, both)
	require.Error(t, err)
	r.store.heal()
	require.NoError(t, r.svc.Recover(t.Context()))

	_, err = r.svc.Amend(t.Context(), r.goalID, both)

	require.NoError(t, err)
	require.NotEqual(t, domain.TaskStateCancelled, r.taskOf(t, "d").State())
	require.Equal(t, []domain.TaskID{r.taskOf(t, "d").ID()}, r.taskOf(t, "e").Deps())
}

func TestAmend_TheGoalIsCheckedOnlyAfterItsPushIsFreeAgain(t *testing.T) {
	r := newAmendRig(t)
	ships := &fakeShips{held: map[domain.GoalID]bool{}}
	r.svc.WithShips(slowRelease{ships})
	free := make(chan bool, 1)
	r.svc.AfterReadiness(func(_ context.Context, id domain.GoalID) {
		_, ok := ships.HoldShip(id)
		free <- ok
	})

	_, err := r.svc.Amend(t.Context(), r.goalID, domain.AmendmentInput{Reason: "Not needed.", Drop: []string{"c"}})

	require.NoError(t, err)
	require.True(t, <-free)
}

type slowRelease struct{ *fakeShips }

func (s slowRelease) HoldShip(id domain.GoalID) (func(), bool) {
	release, ok := s.fakeShips.HoldShip(id)
	return func() {
		time.Sleep(50 * time.Millisecond)
		release()
	}, ok
}
