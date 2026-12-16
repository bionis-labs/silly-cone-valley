package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const (
	roomTask    = "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	roomGoal    = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
	roomProject = "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b"
)

func openedRoom(t *testing.T) (domain.Room, []domain.Event) {
	t.Helper()
	trigger := domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: roomTask, GoalID: roomGoal, ProjectID: roomProject, Attempt: 2}
	id, _ := trigger.DerivedID()
	topic, err := domain.ParseRoomTopic("Review ping-pong on Rate limit: tests")
	require.NoError(t, err)
	r, events, err := domain.OpenRoom(domain.RoomOpening{
		ID: id, Trigger: trigger, Parties: [2]domain.PersonaID{"dinesh", "gilfoyle"}, Moderator: "erlich", Topic: topic,
	}, at)
	require.NoError(t, err)
	return r, events
}

type strangeEvent struct{}

func (strangeEvent) EventName() string { return "strange.thing" }

func (strangeEvent) OccurredAt() time.Time { return at }

func TestStore_TheRoomColumnIsNotPartOfTheHashChainAndIndexesTheRoomsEvents(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	r, events := openedRoom(t)
	_, _, err := s.OpenRoom(t.Context(), r, events...)
	require.NoError(t, err)
	said, saidEvents, err := r.Say(domain.RoomSay{Turn: 1, Persona: "dinesh", Stance: domain.RoomStancePropose, Text: "Add the test."}, at)
	require.NoError(t, err)
	_, err = s.UpdateRoom(t.Context(), r.ID(), func(domain.Room) (domain.Room, []domain.Event, error) { return said, saidEvents, nil })
	require.NoError(t, err)
	var indexed int
	require.NoError(t, rawDB(t, path).QueryRowContext(t.Context(), `SELECT COUNT(*) FROM events WHERE room_id = ?`, r.ID().String()).Scan(&indexed))
	require.Equal(t, 2, indexed)

	_, err = rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET room_id = 'edited' WHERE room_id IS NOT NULL`)

	require.NoError(t, err)
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_ARoomEventAndItsProjectionAreOneTransaction(t *testing.T) {
	s := open(t, newPath(t))
	r, events := openedRoom(t)

	_, _, err := s.OpenRoom(t.Context(), r, append(events, strangeEvent{})...)

	require.Error(t, err)
	_, err = s.GetRoom(t.Context(), r.ID())
	require.ErrorIs(t, err, domain.ErrNotFound, "the room row was rolled back with the failed event")
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Empty(t, entries)
	_, opened, err := s.OpenRoom(t.Context(), r, events...)
	require.NoError(t, err)
	require.True(t, opened, "a failed open leaves the id free")

	_, err = s.UpdateRoom(t.Context(), r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
		next, produced, err := current.Escalate("why", at)
		return next, append(produced, strangeEvent{}), err
	})

	require.Error(t, err)
	stored, err := s.GetRoom(t.Context(), r.ID())
	require.NoError(t, err)
	require.Equal(t, r, stored, "the update was rolled back with the failed event")
}

func TestStore_RoomsSurviveAReopen(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	r, events := openedRoom(t)
	grown, said, err := r.Say(domain.RoomSay{Turn: 1, Persona: "dinesh", Run: "run-1", Stance: domain.RoomStanceObject, Text: "Add the test.", Refs: []string{"a.go:3"}}, at)
	require.NoError(t, err)
	_, _, err = first.OpenRoom(t.Context(), grown, append(events, said...)...)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second := open(t, path)
	rooms, err := second.Rooms(t.Context(), room.Filter{Task: roomTask})
	require.NoError(t, err)

	require.Equal(t, []domain.Room{grown}, rooms.Rooms)
}
