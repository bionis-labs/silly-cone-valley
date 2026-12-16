package goal_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var errBoom = errors.New("boom")

func (r *rig) openTasks(t *testing.T, id string) map[string]domain.Task {
	t.Helper()
	open := map[string]domain.Task{}
	for _, tk := range r.goalTasks(t, id) {
		if tk.State() != domain.TaskStateCancelled {
			open[tk.Contract().Title().String()] = tk
		}
	}
	return open
}

func onlyAPlan() domain.PlanInput {
	return domain.PlanInput{Rationale: "owner said: only a, redone", Items: []domain.PlanItemInput{{
		Key: "a", Role: "builder", Size: "S",
		Contract: domain.ContractInput{Title: "Brand new A", Objective: "the owner's corrected objective", Criteria: []string{"new criterion"}},
		Review:   domain.ReviewChoiceInput{Level: "full", Reason: "The test plan asks for the whole review."},
	}}}
}

func TestApprove_AfterAFailedApproveAndASendBackOnlyTheNewPlansTasksExistAndCarryItsContract(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.store.mu.Lock()
	r.store.failAfter = 2
	r.store.mu.Unlock()
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.Error(t, err)
	r.store.heal()
	require.Len(t, r.goalTasks(t, view.ID), 2)
	r.proposes(onlyAPlan())
	_, err = r.svc.SendBack(t.Context(), view.ID, "only a, and do it differently")
	require.NoError(t, err)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	approved, err := r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Len(t, approved.Tasks, 1)
	open := r.openTasks(t, view.ID)
	require.Len(t, open, 1, "the tasks of the earlier plan are cancelled, only the approved plan's task is left")
	require.Contains(t, open, "Brand new A")
	require.Equal(t, "the owner's corrected objective", open["Brand new A"].Contract().Objective())
	require.Equal(t, []domain.TaskID{open["Brand new A"].ID()}, r.goalState(t, view.ID).Tasks())
	for _, tk := range r.goalTasks(t, view.ID) {
		if tk.Contract().Title().String() != "Brand new A" {
			require.Equal(t, domain.TaskStateCancelled, tk.State(), "the orphan %q must not stay ready", tk.Contract().Title())
		}
	}
}

func TestApprove_ARetryOfTheSamePlanKeepsTheTasksItAlreadyMadeEvenAfterASendBackThatProposesTheSamePlan(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.store.mu.Lock()
	r.store.failAfter = 1
	r.store.mu.Unlock()
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.Error(t, err)
	r.store.heal()
	survivor := r.goalTasks(t, view.ID)[0]
	r.proposes(validPlan())
	_, err = r.svc.SendBack(t.Context(), view.ID, "same again")
	require.NoError(t, err)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()

	_, err = r.svc.Approve(t.Context(), view.ID)

	require.NoError(t, err)
	require.Len(t, r.openTasks(t, view.ID), 3)
	require.Contains(t, mapSlice(r.goalState(t, view.ID).Tasks(), domain.TaskID.String), survivor.ID().String())
}

func TestApprove_AnOrphanLeftByAFailedApproveIsCancelledWhenTheGoalIsCancelled(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.store.mu.Lock()
	r.store.failAfter = 2
	r.store.mu.Unlock()
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.Error(t, err)
	r.store.heal()
	require.Empty(t, r.goalState(t, view.ID).Tasks())
	require.Len(t, r.openTasks(t, view.ID), 2)

	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Empty(t, r.openTasks(t, view.ID))
}

func TestRecover_CancelsTheOrphansOfAGoalThatRunsOnAnotherPlan(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.store.mu.Lock()
	r.store.failAfter = 2
	r.store.mu.Unlock()
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.Error(t, err)
	r.store.heal()
	r.proposes(onlyAPlan())
	_, err = r.svc.SendBack(t.Context(), view.ID, "one task")
	require.NoError(t, err)
	r.awaitGoal(t, view.ID, domain.GoalStateProposed)
	r.svc.Wait()
	r.tasks.failOn[r.goalTasks(t, view.ID)[0].ID().String()] = errBoom
	_, err = r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	require.NotEmpty(t, r.openTasksOtherThan(t, view.ID, "Brand new A"), "the sweep at approval failed for one orphan")
	clear(r.tasks.failOn)

	require.NoError(t, r.svc.Recover(t.Context()))

	require.Equal(t, []string{"Brand new A"}, titlesOfTasks(r.openTasks(t, view.ID)))
}

func (r *rig) openTasksOtherThan(t *testing.T, id, title string) []string {
	t.Helper()
	var others []string
	for name := range r.openTasks(t, id) {
		if name != title {
			others = append(others, name)
		}
	}
	return others
}

func titlesOfTasks(open map[string]domain.Task) []string {
	var titles []string
	for title := range open {
		titles = append(titles, title)
	}
	return titles
}

func TestSendBack_WaitsForAnApproveThatIsCreatingTasksAndThenFindsTheGoalRunning(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	hold := make(chan struct{})
	r.store.mu.Lock()
	r.store.holdSave = hold
	r.store.holding = make(chan struct{}, 1)
	holding := r.store.holding
	r.store.mu.Unlock()
	approving := make(chan error, 1)
	go func() {
		_, err := r.svc.Approve(t.Context(), view.ID)
		approving <- err
	}()
	<-holding
	sending := make(chan error, 1)
	go func() {
		_, err := r.svc.SendBack(t.Context(), view.ID, "too late")
		sending <- err
	}()

	select {
	case err := <-sending:
		close(hold)
		t.Fatalf("the send back did not wait for the approval in progress: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	r.store.mu.Lock()
	r.store.holdSave = nil
	r.store.mu.Unlock()
	close(hold)

	require.NoError(t, <-approving)
	require.ErrorIs(t, <-sending, domain.ErrConflict)
	require.Equal(t, domain.GoalStateRunning, r.goalState(t, view.ID).State())
}
