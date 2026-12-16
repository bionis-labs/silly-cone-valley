package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func stuckTask(t *testing.T) domain.Task {
	t.Helper()
	return goalTaskIn(t, domain.TaskStateChangesRequested)
}

func restart(t *testing.T, task domain.Task, run string) domain.Task {
	t.Helper()
	next, events, err := task.Start("dinesh", domain.RunID(run), goodPin(t), at)
	return advance(t, next, events, err)
}

func roomOpenedOn(t *testing.T, task domain.Task) domain.Room {
	t.Helper()
	trigger := pingPongTrigger()
	trigger.Attempt = task.Attempts()
	room, _, err := domain.OpenRoom(opening(t, trigger), at)
	require.NoError(t, err)
	return room
}

func TestHoldOf_EveryRowOfTheTable(t *testing.T) {
	task := stuckTask(t)
	require.Equal(t, 1, task.Attempts())
	room := roomOpenedOn(t, task)
	deciding := play(t, room, 1, 2, 3, 4, 5, 6)
	agreed := play(t, room, 1, 2, 3, 4, 5, 6, 7, 8)
	escalated, _, err := room.Escalate("a breaker stopped a turn", at)
	require.NoError(t, err)
	ownerClosed, _, err := room.Close(domain.RoomByOwner, "you closed the war room", at)
	require.NoError(t, err)
	engineClosed, _, err := room.Close(domain.RoomByEngine, "the task was cancelled", at)
	require.NoError(t, err)
	ownerDecided, _, err := room.Decide("Use the shared fixture.", at)
	require.NoError(t, err)
	moved := restart(t, task, "r2")

	cases := []struct {
		name string
		room domain.Room
		task domain.Task
		want domain.RoomHold
	}{
		{"open", room, task, domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "in a war room: Review ping-pong on Rate limit: tests"}},
		{"deciding", deciding, task, domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "in a war room: Review ping-pong on Rate limit: tests"}},
		{"escalated", escalated, task, domain.RoomHold{Kind: domain.RoomHoldNeed, Reason: "needs you: a breaker stopped a turn"}},
		{"closed by the owner", ownerClosed, task, domain.RoomHold{Kind: domain.RoomHoldNeed, Reason: "needs you: you closed the war room"}},
		{"closed by the engine", engineClosed, task, domain.RoomHold{}},
		{"decided by an agreement", agreed, task, domain.RoomHold{Kind: domain.RoomHoldResume, Persona: partyA}},
		{"decided by the owner", ownerDecided, task, domain.RoomHold{Kind: domain.RoomHoldResume, Persona: partyA, PastAttempts: true}},
		{"open, the task started again", room, moved, domain.RoomHold{}},
		{"escalated, the task started again", escalated, moved, domain.RoomHold{}},
		{"closed by the owner, the task started again", ownerClosed, moved, domain.RoomHold{}},
		{"decided by an agreement, the task started again", agreed, moved, domain.RoomHold{}},
		{"decided by the owner, the task started again", ownerDecided, moved, domain.RoomHold{}},
		{"closed by the engine, the task started again", engineClosed, moved, domain.RoomHold{}},
	}
	for _, c := range cases {
		require.Equal(t, c.want, domain.HoldOf(c.room, c.task), c.name)
	}
}

func TestHoldOf_AttemptGivenBackBecauseTheRunNeverStartedBringsTheHoldBack(t *testing.T) {
	task := stuckTask(t)
	room := play(t, roomOpenedOn(t, task), 1, 2, 3, 4, 5, 6, 7, 8)
	started := restart(t, task, "r2")
	require.Equal(t, domain.RoomHold{}, domain.HoldOf(room, started))

	released, events, err := started.Release("r2", domain.ReleaseRunNotStarted, at)

	require.NoError(t, err)
	require.NotEmpty(t, events)
	require.Equal(t, task.Attempts(), released.Attempts())
	require.Equal(t, domain.RoomHoldResume, domain.HoldOf(room, released).Kind)
}

func TestHoldOf_ARunThatStartedAndWasStoppedKeepsItsAttempt(t *testing.T) {
	task := stuckTask(t)
	room := roomOpenedOn(t, task)
	started := restart(t, task, "r2")

	released, _, err := started.Release("r2", domain.ReleaseRunStopped, at)

	require.NoError(t, err)
	require.Equal(t, domain.RoomHold{}, domain.HoldOf(room, released))
}

func TestHoldOf_TheOwnersDecisionOnATaskWithItsAttemptsUsedStillResumesPastThem(t *testing.T) {
	task := stuckTask(t)
	for run := range 2 {
		task = restart(t, task, "r"+string(rune('2'+run)))
		submitted, events, err := task.Submit(domain.RunID("r"+string(rune('2'+run))), subjectB(t), fullChecklist(), at)
		task = advance(t, submitted, events, err)
		profile := goodProfile(t)
		settled, events, err := task.Settle(profile, passReceipts(t, profile, subjectB(t), "checklist"), at)
		task = advance(t, settled, events, err)
	}
	require.Equal(t, 3, task.Attempts())
	room := roomOpenedOn(t, task)
	decided, _, err := room.Decide("Do it anyway.", at.Add(time.Hour))
	require.NoError(t, err)

	hold := domain.HoldOf(decided, task)

	require.Equal(t, domain.RoomHold{Kind: domain.RoomHoldResume, Persona: partyA, PastAttempts: true}, hold)
	agreed := play(t, room, 1, 2, 3, 4, 5, 6, 7, 8)
	require.False(t, domain.HoldOf(agreed, task).PastAttempts, "an agreement stays inside the attempt budget")
}

func TestHoldOf_AnOwnerRoomAndAnotherTasksRoomHoldNothing(t *testing.T) {
	task := stuckTask(t)

	require.Equal(t, domain.RoomHold{}, domain.HoldOf(ownerRoom(t), task))
	other := pingPongTrigger()
	other.TaskID = otherTaskUID
	other.Attempt = task.Attempts()
	room, _, err := domain.OpenRoom(opening(t, other), at)
	require.NoError(t, err)
	require.Equal(t, domain.RoomHold{}, domain.HoldOf(room, task))
}
