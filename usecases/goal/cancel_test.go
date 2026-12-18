package goal_test

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

func (r *rig) startTask(t *testing.T, tk domain.Task) {
	t.Helper()
	started, _, err := tk.Start("dinesh", "44444444-4444-4444-8444-444444444444", domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: hash(9)}}), at)
	require.NoError(t, err)
	require.NoError(t, r.store.SaveTask(t.Context(), started))
}

func (r *rig) setState(t *testing.T, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) {
	t.Helper()
	_, err := r.store.UpdateTask(t.Context(), id, change)
	require.NoError(t, err)
}

func TestCancel_StopsTheRunOfAnActiveTaskThenCancelsEveryTaskThatIsNotFinishedAndLeavesFinishedOnesAlone(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	tasks := r.goalTasks(t, view.ID)
	byTitle := map[string]domain.Task{}
	for _, tk := range tasks {
		byTitle[tk.Contract().Title().String()] = tk
	}
	a, b := byTitle["Task a"], byTitle["Task b"]
	r.startTask(t, a)
	r.setState(t, b.ID(), func(tk domain.Task) (domain.Task, []domain.Event, error) { return tk.Cancel(at) })

	cancelled, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.State)
	stopped, cancelCalls := r.tasks.calls()
	require.Equal(t, []string{a.ID().String()}, stopped, "only the active task has a run to stop")
	require.ElementsMatch(t, []string{a.ID().String(), byTitle["Task c"].ID().String()}, cancelCalls)
	states := map[string]string{}
	for _, p := range cancelled.Tasks {
		states[p.Title] = p.State
	}
	require.Equal(t, map[string]string{"Task a": "cancelled", "Task b": "cancelled", "Task c": "cancelled"}, states)
}

func TestCancel_ABrokenTaskDoesNotStopTheOthersAndTheErrorIsReportedAndARetryFinishesTheJob(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	tasks := r.goalTasks(t, view.ID)
	r.tasks.failOn[tasks[0].ID().String()] = errors.New("the task service is down")

	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.Error(t, err)
	require.Equal(t, domain.GoalStateCancelled, r.goalState(t, view.ID).State())
	open := 0
	for _, tk := range r.goalTasks(t, view.ID) {
		if !tk.State().Terminal() {
			open++
		}
	}
	require.Equal(t, 1, open, "the other two were cancelled")
	delete(r.tasks.failOn, tasks[0].ID().String())

	again, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", again.State)
	for _, tk := range r.goalTasks(t, view.ID) {
		require.Equal(t, domain.TaskStateCancelled, tk.State())
	}
}

func TestCancel_AGoalThatIsBeingPlannedStopsItsLiveHostRunAndRecordsNoFailure(t *testing.T) {
	r := newRig(t)
	begun := make(chan struct{})
	r.runs.script = func(goal.StartRun) { close(begun) }
	view := r.submit(t)
	<-begun

	cancelled, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.State)
	eventually.Until(t, func() bool { _, stopped, _ := r.runs.snapshot(); return len(stopped) == 1 }, time.Second, 5*time.Millisecond, "the run is stopped at once, not when it times out")
	r.svc.Wait()
	started, stopped, closed := r.runs.snapshot()
	require.Equal(t, []domain.RunID{started[0].RunID}, stopped)
	require.Len(t, closed, 1)
	g := r.goalState(t, view.ID)
	require.Equal(t, domain.GoalStateCancelled, g.State())
	require.Empty(t, g.Problem())
}

func TestCancel_AShippedOrUnknownGoalIsRefused(t *testing.T) {
	r := newRig(t)

	_, err := r.svc.Cancel(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = r.svc.Cancel(t.Context(), "nope")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestCancel_AProposedGoalIsCancelledWithNoTasksToTouch(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)

	cancelled, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.State)
	stopped, cancelCalls := r.tasks.calls()
	require.Empty(t, stopped)
	require.Empty(t, cancelCalls)
}

func TestRecover_QueuesEveryPlanningGoalOnceAndSweepsTheTasksOfCancelledGoals(t *testing.T) {
	r := newRig(t)
	planning := r.submitWithoutHost(t, "11111111-1111-4111-8111-111111111111")
	proposedGoal := r.proposed(t)
	cancelledGoal := r.cancelledWithOpenTask(t)
	r.proposes(validPlan())

	require.NoError(t, r.svc.Recover(t.Context()))

	r.awaitGoal(t, planning.String(), domain.GoalStateProposed)
	require.Equal(t, domain.GoalStateProposed, r.goalState(t, proposedGoal.ID).State(), "a proposed goal is not planned again")
	eventually.Until(t, func() bool {
		for _, tk := range r.goalTasks(t, cancelledGoal.String()) {
			if !tk.State().Terminal() {
				return false
			}
		}
		return true
	}, 5*time.Second, 5*time.Millisecond)
	r.svc.Wait()
	started, _, _ := r.runs.snapshot()
	recovered := 0
	for _, req := range started {
		if strings.Contains(req.Prompt, "an interrupted goal") {
			recovered++
		}
	}
	require.Equal(t, 1, recovered, "the interrupted goal is planned once")
}

func TestRecover_LeavesAGoalWhoseLastPlanFailedForTheOwnersReplanInsteadOfPlanningItAgainOnEveryStart(t *testing.T) {
	r := newRig(t)
	r.runs.script = func(req goal.StartRun) { r.svc.TurnCompleted(req.RunID) }
	failed := r.submit(t)
	r.awaitProblem(t, failed.ID)
	r.svc.Wait()
	startedBefore, _, _ := r.runs.snapshot()
	require.Len(t, startedBefore, 1)

	require.NoError(t, r.svc.Recover(t.Context()))
	require.NoError(t, r.svc.Recover(t.Context()))
	r.svc.Wait()

	startedAfter, _, _ := r.runs.snapshot()
	require.Len(t, startedAfter, 1, "no new host run: a failed plan waits for the owner")
	require.NotEmpty(t, r.goalState(t, failed.ID).Problem())
	require.Equal(t, domain.GoalStatePlanning, r.goalState(t, failed.ID).State())
}

func TestCancel_ATaskThatMovesWhileItIsCancelledIsLookedAtAgainSoACancelledGoalNeverKeepsARunningTask(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	target := r.goalTasks(t, view.ID)[0]
	r.tasks.conflicts[target.ID().String()] = 2

	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	for _, tk := range r.goalTasks(t, view.ID) {
		require.Equal(t, domain.TaskStateCancelled, tk.State(), tk.Contract().Title().String())
	}
	_, cancelCalls := r.tasks.calls()
	require.Equal(t, 3, countOf(cancelCalls, target.ID().String()), "two refusals and then the cancel that went through")
}

func TestCancel_ATaskThatKeepsMovingEndsInAnErrorThatSaysToCancelAgain(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	r.tasks.conflicts[r.goalTasks(t, view.ID)[0].ID().String()] = 100

	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.ErrorContains(t, err, "cancel the goal again")
}

func countOf(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}

func (r *rig) submitWithoutHost(t *testing.T, id string) domain.GoalID {
	t.Helper()
	goalID, _ := domain.ParseGoalID(id)
	brief, _ := domain.ParseBrief("an interrupted goal")
	g, events := domain.SubmitGoal(goalID, r.project.ID(), brief, []domain.RootCommit{{Root: "repo", Commit: hash(7)}}, at)
	require.NoError(t, r.store.SaveGoal(t.Context(), g, events...))
	return goalID
}

func (r *rig) cancelledWithOpenTask(t *testing.T) domain.GoalID {
	t.Helper()
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	goalID, _ := domain.ParseGoalID(view.ID)
	_, err = r.store.UpdateGoal(t.Context(), goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.Cancel(at) })
	require.NoError(t, err)
	return goalID
}

type fakeShips struct {
	mu      sync.Mutex
	held    map[domain.GoalID]bool
	holds   int
	refused bool
	failure string
}

func (f *fakeShips) ShipFailure(domain.GoalID) string { return f.failure }

func (f *fakeShips) HoldShip(id domain.GoalID) (func(), bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refused || f.held[id] {
		return nil, false
	}
	f.held[id] = true
	f.holds++
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.held, id)
	}, true
}

func TestCancel_ARunningShipRefusesTheCancelWithAPlainConflictAndLeavesTheGoalAndItsTasksAlone(t *testing.T) {
	r := newRig(t)
	ships := &fakeShips{held: map[domain.GoalID]bool{}, refused: true}
	r.svc.WithShips(ships)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	_, err = r.svc.Cancel(t.Context(), view.ID)

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "being pushed right now")
	require.Equal(t, domain.GoalStateRunning, r.goalState(t, view.ID).State())
	_, cancelCalls := r.tasks.calls()
	require.Empty(t, cancelCalls)
}

func TestCancel_HoldsTheShipClaimWhileItCancelsAndGivesItBack(t *testing.T) {
	r := newRig(t)
	ships := &fakeShips{held: map[domain.GoalID]bool{}}
	r.svc.WithShips(ships)
	view := r.proposed(t)

	_, err := r.svc.Cancel(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, 1, ships.holds)
	require.Empty(t, ships.held, "the claim is released once the cancel is done")
}

func TestCancel_AGoalCancelledWithTasksStillOpenSaysSoInItsViewUntilTheyAreCancelled(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	tasks := r.goalTasks(t, view.ID)
	r.tasks.failOn[tasks[0].ID().String()] = errors.New("the task service is down")

	_, err = r.svc.Cancel(t.Context(), view.ID)
	require.Error(t, err)
	reloaded, err := r.svc.Get(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "cancelled", reloaded.State)
	require.Contains(t, reloaded.Problem, "1 of its tasks is still open")
	require.Contains(t, reloaded.Problem, tasks[0].Contract().Title().String())
	require.Contains(t, reloaded.Problem, "Cancel the goal again")
	listed, err := r.svc.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, reloaded.Problem, listed.Goals[0].Problem, "the goals list carries it too")
	delete(r.tasks.failOn, tasks[0].ID().String())
	again, err := r.svc.Cancel(t.Context(), view.ID)
	require.NoError(t, err)
	require.Empty(t, again.Problem, "nothing is open any more")
}
