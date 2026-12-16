package goal_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
)

type approvals struct {
	mu     sync.Mutex
	seen   []goal.Approval
	states []domain.GoalState
	fail   error
	rig    *rig
	t      *testing.T
}

func observe(t *testing.T, r *rig, fail error) *approvals {
	t.Helper()
	a := &approvals{rig: r, t: t, fail: fail}
	r.svc.AfterApprove(a.observe)
	return a
}

func (a *approvals) observe(_ context.Context, approval goal.Approval) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.seen = append(a.seen, approval)
	a.states = append(a.states, a.rig.goalState(a.t, approval.Goal.ID).State())
	return a.fail
}

func (a *approvals) calls() []goal.Approval {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]goal.Approval(nil), a.seen...)
}

func TestAfterApprove_IsToldOnceTheGoalIsApprovedWithItsViewTheApprovalTimeAndTheHost(t *testing.T) {
	r := newRig(t)
	seen := observe(t, r, nil)
	view := r.proposed(t)

	approved, err := r.svc.Approve(t.Context(), view.ID)
	r.svc.Wait()

	require.NoError(t, err)
	calls := seen.calls()
	require.Len(t, calls, 1)
	require.Equal(t, approved, calls[0].Goal)
	require.Equal(t, at, calls[0].At)
	require.Equal(t, domain.PersonaID("erlich"), calls[0].Host)
	require.Equal(t, []domain.GoalState{domain.GoalStateRunning}, seen.states, "the goal is approved before the observer hears of it")
	require.Equal(t, "three parts", calls[0].Goal.Plan.Rationale)
	require.Len(t, calls[0].Goal.Plan.Items, 3)
	require.NotEmpty(t, calls[0].Goal.Plan.Items[0].Task)
}

func TestAfterApprove_ANoticeThatFailsNeverFailsTheApprovalAndTheTasksStillStart(t *testing.T) {
	r := newRig(t)
	seen := observe(t, r, errors.New("the vault is full"))
	view := r.proposed(t)

	approved, err := r.svc.Approve(t.Context(), view.ID)
	r.svc.Wait()

	require.NoError(t, err)
	require.Equal(t, "running", approved.State)
	require.Len(t, seen.calls(), 1)
	require.Len(t, r.goalTasks(t, view.ID), 3)
	require.Equal(t, 1, r.kicker.count())
}

func TestAfterApprove_IsNotToldAgainWhenAnApprovedGoalIsApprovedAgainOrWhenTheApprovalIsRefused(t *testing.T) {
	r := newRig(t)
	seen := observe(t, r, nil)
	view := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)

	_, again := r.svc.Approve(t.Context(), view.ID)
	_, refused := r.svc.Approve(t.Context(), "not-a-goal")
	r.svc.Wait()

	require.NoError(t, again)
	require.Error(t, refused)
	require.Len(t, seen.calls(), 1)
}

func TestApproved_ListsOneApprovalForAGoalSentBackAndApprovedAfterwardsWithThePlanThatWasApproved(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	only := validPlan()
	only.Rationale = "one part"
	only.Items = only.Items[:1]
	r.proposes(only)
	_, err := r.svc.SendBack(t.Context(), view.ID, "fewer tasks")
	require.NoError(t, err)
	eventually.Until(t, func() bool { return r.goalState(t, view.ID).Plan().Rationale() == "one part" }, 5*time.Second, 5*time.Millisecond)
	r.svc.Wait()
	before, err := r.svc.Approved(t.Context())
	require.NoError(t, err)
	require.Empty(t, before, "a plan that was sent back or never approved is no approval")

	_, err = r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	listed, err := r.svc.Approved(t.Context())

	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, view.ID, listed[0].Goal.ID)
	require.Equal(t, at, listed[0].At)
	require.Equal(t, domain.PersonaID("erlich"), listed[0].Host)
	require.Equal(t, "one part", listed[0].Goal.Plan.Rationale)
	require.Len(t, listed[0].Goal.Plan.Items, 1)
}

func TestApproved_ListsTheApprovalOfACancelledGoalAndSkipsGoalsStillBeingPlanned(t *testing.T) {
	r := newRig(t)
	approvedView := r.proposed(t)
	_, err := r.svc.Approve(t.Context(), approvedView.ID)
	require.NoError(t, err)
	_, err = r.svc.Cancel(t.Context(), approvedView.ID)
	require.NoError(t, err)
	r.proposes()
	waiting := r.submit(t)

	listed, err := r.svc.Approved(t.Context())

	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, approvedView.ID, listed[0].Goal.ID)
	require.NotEqual(t, waiting.ID, listed[0].Goal.ID)
}

func TestAfterApprove_AHookThatCancelsTheGoalItWasToldAboutDoesNotDeadlockWithTheApproval(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	r.svc.AfterApprove(func(ctx context.Context, a goal.Approval) error {
		_, err := r.svc.Cancel(ctx, a.Goal.ID)
		return err
	})
	done := make(chan error, 1)
	go func() {
		_, err := r.svc.Approve(t.Context(), view.ID)
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the approval and a cancel from its hook wait for each other")
	}
	r.svc.Wait()

	require.Equal(t, domain.GoalStateCancelled, r.goalState(t, view.ID).State())
}

func TestAfterApprove_TheTimeTheHookHearsIsTheTimeOnTheApprovedEventWhateverTheClockDoesBetweenReads(t *testing.T) {
	r := newRigOn(t, &counterEnv{ticking: true})
	view := r.proposed(t)
	var heard goal.Approval
	r.svc.AfterApprove(func(_ context.Context, a goal.Approval) error {
		heard = a
		return nil
	})

	_, err := r.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	r.svc.Wait()
	listed, err := r.svc.Approved(t.Context())

	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.Equal(t, listed[0].At, heard.At)
}

func TestAfterApprove_ARequestThatIsCancelledAfterTheApprovalDoesNotLoseTheHostLookupOrTheNotice(t *testing.T) {
	r := newRig(t)
	seen := observe(t, r, nil)
	view := r.proposed(t)
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := r.svc.Approve(cancelled, view.ID)
	r.svc.Wait()

	require.NoError(t, err)
	calls := seen.calls()
	require.Len(t, calls, 1)
	require.Equal(t, domain.PersonaID("erlich"), calls[0].Host)
}

func TestAfterApprove_ASlowHookNeverDelaysTheReturnOfTheApproval(t *testing.T) {
	r := newRig(t)
	view := r.proposed(t)
	started, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	r.svc.AfterApprove(func(context.Context, goal.Approval) error {
		close(started)
		<-release
		return nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := r.svc.Approve(t.Context(), view.ID)
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the approval waits for its hook")
	}

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the hook never ran")
	}
	require.Equal(t, domain.GoalStateRunning, r.goalState(t, view.ID).State())
}

func TestAfterApprove_AServiceThatIsDrainedStartsNoHookAndDrainWaitsForOneThatIsRunning(t *testing.T) {
	r := newRig(t)
	first := r.proposed(t)
	second := r.proposed(t)
	release := make(chan struct{})
	finished := make(chan struct{})
	started := make(chan struct{})
	r.svc.AfterApprove(func(context.Context, goal.Approval) error {
		close(started)
		<-release
		close(finished)
		return nil
	})
	_, err := r.svc.Approve(t.Context(), first.ID)
	require.NoError(t, err)
	<-started
	drained := make(chan struct{})
	go func() {
		r.svc.Drain()
		close(drained)
	}()

	select {
	case <-drained:
		t.Fatal("drain returned while a hook was still running")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	select {
	case <-drained:
	case <-time.After(5 * time.Second):
		t.Fatal("drain never returned")
	}
	<-finished

	later := observe(t, r, nil)
	_, err = r.svc.Approve(t.Context(), second.ID)
	require.NoError(t, err)
	r.svc.Wait()
	require.Empty(t, later.calls())
}
