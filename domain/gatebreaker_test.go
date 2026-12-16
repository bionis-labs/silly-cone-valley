package domain_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func commitN(n int) string { return fmt.Sprintf("%040x", n) }

func receipt(gate string, commit int, verdict domain.ReceiptVerdict) domain.Event {
	return domain.ReceiptRecorded{TaskScope: domain.TaskScope{TaskID: taskUID}, ReceiptID: fmt.Sprint(gate, commit, verdict), Gate: gate, Commit: commitN(commit), Verdict: verdict, At: at}
}

func failed(commit int) domain.Event { return receipt("checklist", commit, domain.VerdictFail) }

func TestGateWatch_ThreeFailingSubmissionsInARowTrip(t *testing.T) {
	profile := goodProfile(t)

	cases := []struct {
		name    string
		history []domain.Event
		count   int
		tripped bool
	}{
		{"nothing yet", nil, 0, false},
		{"one failure", []domain.Event{failed(1)}, 1, false},
		{"two failures", []domain.Event{failed(1), failed(2)}, 2, false},
		{"three failures", []domain.Event{failed(1), failed(2), failed(3)}, 3, true},
		{"four failures", []domain.Event{failed(1), failed(2), failed(3), failed(4)}, 4, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := domain.WatchGates(profile, c.history)

			require.Equal(t, c.count, w.Failures())
			trip := w.Trip(commitN(c.count), true)
			require.Equal(t, c.tripped, trip.Tripped())
			if c.tripped {
				require.Equal(t, domain.BreakerTrip{Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: c.count, Detail: "three gate failures in a row"}, trip)
			}
		})
	}
}

func TestGateWatch_AnOldStreakNeverFreezesASubmissionThatIsNotItsLastFailure(t *testing.T) {
	profile := goodProfile(t)
	old := []domain.Event{failed(1), failed(2), failed(3)}
	withPass := append(slices.Clone(old), receipt("guard", 4, domain.VerdictPass))

	require.True(t, domain.WatchGates(profile, old).Trip(commitN(3), true).Tripped(), "the third failing commit is the one being checked")
	require.False(t, domain.WatchGates(profile, old).Trip(commitN(4), true).Tripped(), "a new submission that has not failed")
	require.False(t, domain.WatchGates(profile, withPass).Trip(commitN(4), true).Tripped(), "a new submission that is passing its gates")
	require.True(t, domain.WatchGates(profile, append(slices.Clone(old), failed(4))).Trip(commitN(4), true).Tripped(), "the fourth failure finds the old streak and freezes")
}

func TestGateWatch_PassingGatesBeforeTheFailingOneDoNotHideTheFailure(t *testing.T) {
	profile := goodProfile(t)
	history := []domain.Event{
		receipt("guard", 1, domain.VerdictPass), failed(1),
		receipt("guard", 2, domain.VerdictPass), failed(2),
		receipt("guard", 3, domain.VerdictPass), failed(3),
	}

	require.Equal(t, 3, domain.WatchGates(profile, history).Failures())
}

func TestGateWatch_AVerifiedSubmissionStartsTheCountOver(t *testing.T) {
	profile := goodProfile(t)
	verified := domain.TaskVerified{TaskScope: domain.TaskScope{TaskID: taskUID}, Commit: commitN(3), At: at}

	w := domain.WatchGates(profile, []domain.Event{failed(1), failed(2), verified, failed(4), failed(5)})

	require.Equal(t, 2, w.Failures())
	require.False(t, w.Trip(commitN(5), true).Tripped())
	require.True(t, domain.WatchGates(profile, []domain.Event{failed(1), failed(2), verified, failed(4), failed(5), failed(6)}).Trip(commitN(6), true).Tripped())
}

func TestGateWatch_ReachingTheReviewMeansTheGatesBeforeItPassedSoTheCountStartsOver(t *testing.T) {
	profile := goodProfile(t)

	w := domain.WatchGates(profile, []domain.Event{failed(1), failed(2), receipt("review", 3, domain.VerdictFail), failed(4), failed(5)})

	require.Equal(t, 2, w.Failures())
	require.False(t, w.Trip(commitN(5), true).Tripped())
}

func TestGateWatch_ARequestForChangesFromTheReviewIsNotAGateFailure(t *testing.T) {
	profile := goodProfile(t)
	history := []domain.Event{receipt("review", 1, domain.VerdictFail), receipt("review", 2, domain.VerdictFail), receipt("review", 3, domain.VerdictFail), receipt("review", 4, domain.VerdictFail)}

	w := domain.WatchGates(profile, history)

	require.Zero(t, w.Failures())
	require.False(t, w.Trip(commitN(4), true).Tripped())
}

func TestGateWatch_TheSameReceiptTwiceOrTwoFailuresOnOneCommitCountOnce(t *testing.T) {
	profile := goodProfile(t)

	w := domain.WatchGates(profile, []domain.Event{failed(1), failed(1), receipt("guard", 1, domain.VerdictFail), failed(2), failed(2)})

	require.Equal(t, 2, w.Failures())
	require.False(t, w.Trip(commitN(2), true).Tripped())
}

func TestGateWatch_AnUnfreezeStartsTheCountOver(t *testing.T) {
	profile := goodProfile(t)
	unfrozen := domain.TaskUnfrozen{TaskScope: domain.TaskScope{TaskID: taskUID}, At: at}

	w := domain.WatchGates(profile, []domain.Event{failed(1), failed(2), failed(3), unfrozen, failed(4)})

	require.Equal(t, 1, w.Failures())
	require.False(t, w.Trip(commitN(4), true).Tripped())
}

func TestGateWatch_ATripAlreadyWrittenIsNotDueAgain(t *testing.T) {
	profile := goodProfile(t)
	written := domain.TaskBreakerTripped{TaskScope: domain.TaskScope{TaskID: taskUID}, Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Enforced: false, At: at}
	history := []domain.Event{failed(1), failed(2), failed(3), written}

	require.False(t, domain.WatchGates(profile, history).Trip(commitN(3), false).Tripped())
	require.False(t, domain.WatchGates(profile, append(history, failed(4))).Trip(commitN(4), false).Tripped(), "with the breakers still off a logged trip is not logged again")
	require.True(t, domain.WatchGates(profile, append(history, failed(4))).Trip(commitN(4), true).Tripped(), "switched on, the next failing submission freezes the task")
	require.True(t, domain.WatchGates(profile, append(history, domain.TaskUnfrozen{TaskScope: domain.TaskScope{TaskID: taskUID}, At: at}, failed(5), failed(6), failed(7))).Trip(commitN(7), true).Tripped())
	enforced := written
	enforced.Enforced = true
	require.False(t, domain.WatchGates(profile, []domain.Event{failed(1), failed(2), failed(3), enforced, failed(4)}).Trip(commitN(4), true).Tripped(), "an enforced trip is not due again")
	require.False(t, domain.WatchGates(profile, []domain.Event{failed(1), failed(2), failed(3), enforced, failed(4)}).Trip(commitN(4), false).Tripped())
}

func TestGateWatch_ATripOfAnotherBreakerIsNotOurs(t *testing.T) {
	profile := goodProfile(t)
	other := domain.TaskBreakerTripped{TaskScope: domain.TaskScope{TaskID: taskUID}, Breaker: domain.BreakerKind("forbidden_attempts"), Action: domain.BreakerFreeze, At: at}

	require.True(t, domain.WatchGates(profile, []domain.Event{failed(1), failed(2), failed(3), other}).Trip(commitN(3), true).Tripped())
}

func TestGateWatch_ObservingDoesNotDisturbAnEarlierWatch(t *testing.T) {
	profile := goodProfile(t)
	earlier := domain.WatchGates(profile, []domain.Event{failed(1), failed(2)})

	_ = earlier.Observe(failed(3))

	require.Equal(t, 2, earlier.Failures())
}

func TestTask_TripBreakerFreezesAVerifyingTaskAndWritesTheTripFirst(t *testing.T) {
	verifying := taskIn(t, domain.TaskStateVerifying)
	trip := domain.WatchGates(goodProfile(t), []domain.Event{failed(1), failed(2), failed(3)}).Trip(commitN(3), true)

	frozen, events, err := verifying.TripBreaker(trip, true, at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateFrozen, frozen.State())
	require.Equal(t, "three gate failures in a row", frozen.FrozenBecause())
	require.Equal(t, []domain.Event{
		domain.TaskBreakerTripped{TaskScope: domain.TaskScope{TaskID: taskUID}, Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Detail: "three gate failures in a row", Enforced: true, At: at},
		domain.TaskFrozen{TaskScope: domain.TaskScope{TaskID: taskUID}, Reason: "three gate failures in a row", At: at},
	}, events)
}

func TestTask_TripBreakerNotEnforcedOnlyWritesTheTrip(t *testing.T) {
	verifying := taskIn(t, domain.TaskStateVerifying)
	trip := domain.BreakerTrip{Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Detail: domain.GateFailuresFreezeReason()}

	same, events, err := verifying.TripBreaker(trip, false, at)

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateVerifying, same.State())
	require.Len(t, events, 1)
	require.False(t, events[0].(domain.TaskBreakerTripped).Enforced)
}

func TestTask_TripBreakerNeverFreezesATaskThatIsNotBeingChecked(t *testing.T) {
	trip := domain.BreakerTrip{Breaker: domain.BreakerGateFailures, Action: domain.BreakerFreeze, Count: 3, Detail: domain.GateFailuresFreezeReason()}
	for _, state := range []domain.TaskState{
		domain.TaskStateReady, domain.TaskStateActive, domain.TaskStateChangesRequested, domain.TaskStateVerified,
		domain.TaskStateDone, domain.TaskStateFrozen, domain.TaskStateCancelled,
	} {
		t.Run(string(state), func(t *testing.T) {
			task := taskIn(t, state)

			same, events, err := task.TripBreaker(trip, true, at)

			require.ErrorIs(t, err, domain.ErrConflict)
			require.Empty(t, events)
			require.Equal(t, state, same.State())
		})
	}
}
