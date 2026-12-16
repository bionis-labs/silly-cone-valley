package verify_test

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/verify"
)

func (r *rig) resubmit(t *testing.T, n int) {
	t.Helper()
	subject, err := domain.ParseSubject(fmt.Sprintf("%040x", n), fmt.Sprintf("%040x", n+1000))
	require.NoError(t, err)
	_, err = r.store.UpdateTask(t.Context(), r.task.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) {
		started, first, err := k.Start("erlich", runUID, k.Pin(), at)
		if err != nil {
			return k, nil, err
		}
		submitted, second, err := started.Submit(runUID, subject, []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}}, at)
		return submitted, append(first, second...), err
	})
	require.NoError(t, err)
}

func (r *rig) failAttempt(t *testing.T, n int) domain.Task {
	t.Helper()
	if n > 1 {
		r.resubmit(t, n)
	}
	r.checker.failing = "checklist"
	got, err := r.svc.Verify(t.Context(), r.task.ID())
	require.NoError(t, err)
	return got
}

func (r *rig) count(t *testing.T, name string) int {
	t.Helper()
	n := 0
	for _, e := range r.events(t) {
		if e == name {
			n++
		}
	}
	return n
}

func TestGateBreaker_TheThirdFailingSubmissionFreezesTheTaskAndNotBefore(t *testing.T) {
	r := newRig(t)

	require.Equal(t, domain.TaskStateChangesRequested, r.failAttempt(t, 1).State())
	require.Equal(t, domain.TaskStateChangesRequested, r.failAttempt(t, 2).State())
	require.Zero(t, r.count(t, "task.breaker_tripped"))
	third := r.failAttempt(t, 3)

	require.Equal(t, domain.TaskStateFrozen, third.State())
	require.Equal(t, "three gate failures in a row", third.FrozenBecause())
	require.Equal(t, domain.TaskStateFrozen, r.stored(t).State())
	require.Equal(t, 1, r.count(t, "task.breaker_tripped"))
	require.Equal(t, 1, r.count(t, "task.frozen"))
	require.Equal(t, 2, r.count(t, "task.changes_requested"), "the frozen submission is not also sent back")
	require.Equal(t, []domain.TaskState{domain.TaskStateChangesRequested, domain.TaskStateChangesRequested}, r.observer.states(), "nobody is told a frozen task settled")
}

func TestGateBreaker_ThePersonaIsNotHandedAFrozenTaskAndTheOwnerCanUnfreezeIt(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.failAttempt(t, 3)

	_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) {
		return k.Start("erlich", runUID, k.Pin(), at)
	})
	require.ErrorIs(t, err, domain.ErrConflict, "a frozen task does not start")
	_, err = r.store.UpdateTask(t.Context(), r.task.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) { return k.Unfreeze(at) })
	require.NoError(t, err)

	require.Equal(t, domain.TaskStateReady, r.stored(t).State())
	require.Empty(t, r.stored(t).FrozenBecause())
}

func TestGateBreaker_AnUnfreezeStartsTheCountOverSoTheNextFreezeNeedsThreeMore(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.failAttempt(t, 3)
	_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) { return k.Unfreeze(at) })
	require.NoError(t, err)

	require.Equal(t, domain.TaskStateChangesRequested, r.failAttempt(t, 4).State())
	require.Equal(t, domain.TaskStateChangesRequested, r.failAttempt(t, 5).State())
	require.Equal(t, domain.TaskStateFrozen, r.failAttempt(t, 6).State())
	require.Equal(t, 2, r.count(t, "task.breaker_tripped"))
}

func TestGateBreaker_TwoFailuresThenAPassingSubmissionIsVerifiedAndNeverFrozen(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.resubmit(t, 3)
	r.checker.failing = ""
	passed, err := r.svc.Verify(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, passed.State())

	require.Zero(t, r.count(t, "task.breaker_tripped"))
	require.Equal(t, domain.TaskStateVerified, r.stored(t).State())
}

func (r *rig) seedOldFailures(t *testing.T, commits ...int) {
	t.Helper()
	failing, err := domain.ParseGateID("checklist")
	require.NoError(t, err)
	for _, n := range commits {
		subject, err := domain.ParseSubject(fmt.Sprintf("%040x", n), fmt.Sprintf("%040x", n+1000))
		require.NoError(t, err)
		receipt, err := domain.NewReceipt(r.task.ID(), failing, subject, domain.VerdictFail, nil, at, at.Add(time.Second))
		require.NoError(t, err)
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}
}

func TestGateBreaker_ATaskWithThreeOldFailuresAndNoTripWhoseNewSubmissionPassesIsReviewedNotFrozen(t *testing.T) {
	r := newRig(t)
	r.seedOldFailures(t, 1, 2, 3)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerified, got.State())
	require.Zero(t, r.count(t, "task.breaker_tripped"))
	require.Zero(t, r.count(t, "task.frozen"))
}

func TestGateBreaker_ATaskWithThreeOldFailuresAndNoTripWhoseNewSubmissionFailsTooIsFrozen(t *testing.T) {
	r := newRig(t)
	r.seedOldFailures(t, 1, 2, 3)
	r.checker.failing = "checklist"

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateFrozen, got.State())
	require.Equal(t, 1, r.count(t, "task.breaker_tripped"))
}

func TestGateBreaker_AnEngineThatCrashedBetweenTheThirdReceiptAndTheFreezeFreezesOnTheNextLook(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.resubmit(t, 3)
	r.checker.failing = "checklist"
	made, err := r.checker.Check(t.Context(), r.stored(t), domain.Project{}, r.profile, nil)
	require.NoError(t, err)
	for _, receipt := range made {
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}
	restarted := verify.New(r.store, r.checker, env{}).WithObserver(r.observer)
	t.Cleanup(restarted.Drain)

	require.NoError(t, restarted.Recover(t.Context()))
	restarted.Wait()

	require.Equal(t, domain.TaskStateFrozen, r.stored(t).State())
	require.Equal(t, 1, r.count(t, "task.breaker_tripped"))
}

func TestGateBreaker_ARestartAfterTheFreezeLeavesTheFrozenTaskAloneAndWritesNothingMore(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.failAttempt(t, 3)
	before := len(r.events(t))
	restarted := verify.New(r.store, r.checker, env{}).WithObserver(r.observer)
	t.Cleanup(restarted.Drain)

	require.NoError(t, restarted.Recover(t.Context()))
	restarted.Wait()
	again, err := restarted.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateFrozen, again.State())
	require.Len(t, r.events(t), before)
}

func TestGateBreaker_WithTheBreakersOffTheTripIsWrittenOnceAndTheTaskIsSettledAsBefore(t *testing.T) {
	r := newRig(t)
	r.svc.WithBreakers(func() bool { return false })

	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	third := r.failAttempt(t, 3)
	fourth := r.failAttempt(t, 4)

	require.Equal(t, domain.TaskStateChangesRequested, third.State())
	require.Equal(t, domain.TaskStateChangesRequested, fourth.State())
	require.Equal(t, 1, r.count(t, "task.breaker_tripped"), "one trip for the streak, not one for each look")
	require.Zero(t, r.count(t, "task.frozen"))
	entries, err := r.store.TaskHistory(t.Context(), r.task.ID(), 0, 100)
	require.NoError(t, err)
	for _, entry := range entries {
		if tripped, ok := entry.Event.(domain.TaskBreakerTripped); ok {
			require.False(t, tripped.Enforced)
			require.Equal(t, 3, tripped.Count)
		}
	}
}

func TestGateBreaker_SwitchedOnAfterALoggedTripTheNextFailingSubmissionFreezesTheTask(t *testing.T) {
	r := newRig(t)
	var on atomic.Bool
	r.svc.WithBreakers(on.Load)

	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	third := r.failAttempt(t, 3)
	on.Store(true)
	fourth := r.failAttempt(t, 4)

	require.Equal(t, domain.TaskStateChangesRequested, third.State())
	require.Equal(t, domain.TaskStateFrozen, fourth.State())
	require.Equal(t, 2, r.count(t, "task.breaker_tripped"), "the logged trip and the enforced one")
	require.Equal(t, 1, r.count(t, "task.frozen"))
}

func TestGateBreaker_ATaskThatIsCancelledWhileItsThirdCheckRunsIsNeverFrozenLate(t *testing.T) {
	r := newRig(t)
	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	r.resubmit(t, 3)
	r.checker.failing = "checklist"
	r.checker.during = func() {
		_, err := r.store.UpdateTask(t.Context(), r.task.ID(), func(k domain.Task) (domain.Task, []domain.Event, error) { return k.Cancel(at) })
		require.NoError(t, err)
	}

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorIs(t, err, domain.ErrConflict, "the trip meets a task that is no longer being checked and gives way")
	require.Equal(t, domain.TaskStateCancelled, r.stored(t).State())
	require.Zero(t, r.count(t, "task.frozen"))
	require.Zero(t, r.count(t, "task.breaker_tripped"))
}

func TestGateBreaker_ATaskWhoseHistoryRunsToSeveralPagesIsStillCountedFromTheFirstEventToTheLast(t *testing.T) {
	r := newRig(t)
	guard, err := domain.ParseGateID("guard")
	require.NoError(t, err)
	for i := range 1100 {
		subject, err := domain.ParseSubject(fmt.Sprintf("%040x", 100000+i), fmt.Sprintf("%040x", 200000+i))
		require.NoError(t, err)
		receipt, err := domain.NewReceipt(r.task.ID(), guard, subject, domain.VerdictPass, nil, at, at.Add(time.Second))
		require.NoError(t, err)
		require.NoError(t, r.store.SaveReceipt(t.Context(), receipt, receipt.Recorded()))
	}

	r.failAttempt(t, 1)
	r.failAttempt(t, 2)
	third := r.failAttempt(t, 3)

	require.Equal(t, domain.TaskStateFrozen, third.State())
}
