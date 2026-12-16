package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestEngagementOf_AnUnfinishedTaskAssignedToThePersonaEngagesThem(t *testing.T) {
	active := restart(t, stuckTask(t), "r2")

	require.Equal(t, domain.EngagementAssigned, domain.EngagementOf([]domain.Task{active}, nil, nil, "dinesh"))
	require.Equal(t, domain.EngagementNone, domain.EngagementOf([]domain.Task{active}, nil, nil, "carla"))
	require.Equal(t, domain.EngagementNone, domain.EngagementOf(nil, nil, nil, "dinesh"))
}

func TestEngagementOf_AWarRoomAgreementBindsTheTaskToPartyAUntilItIsResumed(t *testing.T) {
	task := stuckTask(t)
	agreed := agreedRoomOn(t, task)
	released, _, err := restart(t, task, "r2").Release("r2", domain.ReleaseRunFailed, at)
	require.NoError(t, err)

	bound := domain.EngagementOf([]domain.Task{released}, []domain.Room{agreed}, nil, partyA)

	require.Equal(t, domain.EngagementBound, bound)
	require.Equal(t, domain.EngagementNone, domain.EngagementOf([]domain.Task{released}, []domain.Room{agreed}, nil, "carla"))
	require.Equal(t, domain.EngagementNone, domain.EngagementOf([]domain.Task{released}, nil, nil, partyA))
}

func openOwnerRoom(t *testing.T) domain.Room {
	t.Helper()
	topic, err := domain.ParseRoomTopic("Should the parser be streaming?")
	require.NoError(t, err)
	opened, _, err := domain.OpenRoom(domain.RoomOpening{
		ID: "dddddddd-dddd-4ddd-8ddd-dddddddddddd", Trigger: domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: topic,
	}, time.Now())
	require.NoError(t, err)
	require.True(t, opened.State().Live())
	return opened
}

func TestEngagementOf_APartyOfAnOpenWarRoomIsEngagedAndAPartyOfAnEndedOneIsNot(t *testing.T) {
	opened := openOwnerRoom(t)

	require.Equal(t, domain.EngagementInRoom, domain.EngagementOf(nil, []domain.Room{opened}, nil, "gilfoyle"))
	require.Equal(t, domain.EngagementInRoom, domain.EngagementOf(nil, []domain.Room{opened}, nil, "dinesh"))
	require.Equal(t, domain.EngagementNone, domain.EngagementOf(nil, []domain.Room{opened}, nil, "carla"))
	closed, _, err := opened.Close(domain.RoomByOwner, "done", time.Now())
	require.NoError(t, err)
	require.Equal(t, domain.EngagementNone, domain.EngagementOf(nil, []domain.Room{closed}, nil, "gilfoyle"))
}

func TestEngagementOf_APartyWithAnUnfinishedTaskIsInTheRoomFirstSoTheRoomHoldsThem(t *testing.T) {
	active := restart(t, stuckTask(t), "r2")
	opened := openOwnerRoom(t)

	got := domain.EngagementOf([]domain.Task{active}, []domain.Room{opened}, nil, "dinesh")

	require.Equal(t, domain.EngagementInRoom, got)
	require.True(t, got.HoldsSendHome())
}

func TestEngagementOf_TheModeratorOfAnOpenRoomIsEngagedUntilItEnds(t *testing.T) {
	opened := openOwnerRoom(t)

	require.Equal(t, domain.EngagementModerating, domain.EngagementOf(nil, []domain.Room{opened}, nil, "erlich"))
	require.True(t, domain.EngagementModerating.HoldsSendHome())
	closed, _, err := opened.Close(domain.RoomByOwner, "done", time.Now())
	require.NoError(t, err)
	require.Equal(t, domain.EngagementNone, domain.EngagementOf(nil, []domain.Room{closed}, nil, "erlich"))
}

func TestEngagementOf_AnActiveTaskWhoseRunStoppedCanBeResumedAndHoldsASendHomeWhileAPlainAssignmentDoesNot(t *testing.T) {
	active := restart(t, stuckTask(t), "r2")

	resumable := domain.EngagementOf([]domain.Task{active}, nil, []domain.RunID{"r2"}, "dinesh")
	other := domain.EngagementOf([]domain.Task{active}, nil, []domain.RunID{"r9"}, "dinesh")

	require.Equal(t, domain.EngagementResumable, resumable)
	require.True(t, resumable.HoldsSendHome())
	require.Equal(t, domain.EngagementAssigned, other)
	require.False(t, other.HoldsSendHome())
	require.False(t, domain.EngagementBound.HoldsSendHome())
	require.False(t, domain.EngagementNone.HoldsSendHome())
}
