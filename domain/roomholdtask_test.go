package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func agreedRoomOn(t *testing.T, task domain.Task) domain.Room {
	t.Helper()
	return play(t, roomOpenedOn(t, task), 1, 2, 3, 4, 5, 6, 7, 8)
}

func TestHoldOfTask_APendingRoomOutranksADecidedOneAndANeedOutranksAResume(t *testing.T) {
	task := stuckTask(t)
	open := roomOpenedOn(t, task)
	agreed := agreedRoomOn(t, task)
	escalated, _, err := roomOpenedOn(t, task).Escalate("a breaker stopped a turn", at)
	require.NoError(t, err)

	require.Equal(t, domain.RoomHoldWait, domain.HoldOfTask([]domain.Room{agreed, open}, task).Kind)
	require.Equal(t, domain.RoomHoldNeed, domain.HoldOfTask([]domain.Room{agreed, escalated}, task).Kind)
	require.Equal(t, domain.RoomHoldResume, domain.HoldOfTask([]domain.Room{agreed}, task).Kind)
	require.Equal(t, domain.RoomHold{}, domain.HoldOfTask(nil, task))
}

func TestHoldOfTask_AnOwnerRoomHoldsNothing(t *testing.T) {
	require.Equal(t, domain.RoomHold{}, domain.HoldOfTask([]domain.Room{ownerRoom(t)}, stuckTask(t)))
}

func TestHoldOfTask_AResumedRunThatEndedWithoutSubmittingKeepsTheTaskOnPartyA(t *testing.T) {
	task := stuckTask(t)
	agreed := agreedRoomOn(t, task)
	started := restart(t, task, "r2")
	require.Equal(t, domain.RoomHold{}, domain.HoldOfTask([]domain.Room{agreed}, started), "the start ended the hold and the task is active")

	for _, reason := range []domain.ReleaseReason{domain.ReleaseRunStopped, domain.ReleaseRunFailed} {
		released, _, err := started.Release("r2", reason, at)
		require.NoError(t, err)
		require.Equal(t, domain.RoomHold{}, domain.HoldOf(agreed, released), "HoldOf alone has let go of the task")

		hold := domain.HoldOfTask([]domain.Room{agreed}, released)

		require.Equal(t, domain.RoomHold{Kind: domain.RoomHoldBound, Persona: partyA}, hold, string(reason))
	}
}

func TestHoldOfTask_ARunThatNeverStartedGivesTheHoldBackAsAResume(t *testing.T) {
	task := stuckTask(t)
	agreed := agreedRoomOn(t, task)
	released, _, err := restart(t, task, "r2").Release("r2", domain.ReleaseRunNotStarted, at)
	require.NoError(t, err)

	require.Equal(t, domain.RoomHoldResume, domain.HoldOfTask([]domain.Room{agreed}, released).Kind)
}

func TestHoldOfTask_TheBindingEndsWhenTheResumedRunSubmittedAndWasSentBack(t *testing.T) {
	task := stuckTask(t)
	agreed := agreedRoomOn(t, task)
	started := restart(t, task, "r2")
	submitted, events, err := started.Submit("r2", subjectB(t), fullChecklist(), at)
	sent := advance(t, submitted, events, err)
	profile := goodProfile(t)
	settled, events, err := sent.Settle(profile, passReceipts(t, profile, subjectB(t), "checklist"), at)
	back := advance(t, settled, events, err)
	require.Equal(t, domain.TaskStateChangesRequested, back.State())

	require.Equal(t, domain.RoomHold{}, domain.HoldOfTask([]domain.Room{agreed}, back))
}

func TestHoldOfTask_OnlyTheNewestDecisionBindsAndAClosedRoomDoesNot(t *testing.T) {
	task := stuckTask(t)
	agreed := agreedRoomOn(t, task)
	closed, _, err := roomOpenedOn(t, task).Close(domain.RoomByOwner, "you closed the war room", at)
	require.NoError(t, err)
	released, _, err := restart(t, task, "r2").Release("r2", domain.ReleaseRunFailed, at)
	require.NoError(t, err)

	require.Equal(t, domain.RoomHold{}, domain.HoldOfTask([]domain.Room{closed}, released))
	require.Equal(t, partyA, domain.HoldOfTask([]domain.Room{closed, agreed}, released).Persona)
}

func TestHoldOfTask_TheBindingKeepsTheOwnersPermissionToGoPastTheAttempts(t *testing.T) {
	task := stuckTask(t)
	ownerDecided, _, err := roomOpenedOn(t, task).Decide("Do it anyway.", at)
	require.NoError(t, err)
	agreed := agreedRoomOn(t, task)
	released, _, err := restart(t, task, "r2").Release("r2", domain.ReleaseRunFailed, at)
	require.NoError(t, err)

	require.Equal(t, domain.RoomHold{Kind: domain.RoomHoldBound, Persona: partyA, PastAttempts: true}, domain.HoldOfTask([]domain.Room{ownerDecided}, released), "the resumed run failed: one retry is allowed")
	require.Equal(t, domain.RoomHold{Kind: domain.RoomHoldBound, Persona: partyA}, domain.HoldOfTask([]domain.Room{agreed}, released))

	retried, _, err := restart(t, released, "r3").Release("r3", domain.ReleaseRunFailed, at)
	require.NoError(t, err)
	require.Equal(t, 3, retried.Attempts())
	require.Equal(t, domain.RoomHold{Kind: domain.RoomHoldBound, Persona: partyA}, domain.HoldOfTask([]domain.Room{ownerDecided}, retried), "the retry failed too: the normal attempt check applies again")
}
