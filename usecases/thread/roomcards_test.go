package thread_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type fakeRooms struct {
	cards map[domain.PersonaID][]thread.RoomCard
	asked []domain.PersonaID
	err   error
}

func (f *fakeRooms) Cards(_ context.Context, persona domain.PersonaID) ([]thread.RoomCard, error) {
	f.asked = append(f.asked, persona)
	return f.cards[persona], f.err
}

func roomCard(seq uint64, id, role string) thread.RoomCard {
	return thread.RoomCard{Seq: seq, Room: id, Topic: "Where does the limiter live?", Role: role, State: "decided", Decision: "Keep it in the middleware.", Task: "t1", Goal: "g1"}
}

func TestThread_EveryPersonaGetsTheRoomCardsItsRoomsLeftWhateverItsRoleAndOthersGetNone(t *testing.T) {
	rooms := &fakeRooms{cards: map[domain.PersonaID][]thread.RoomCard{
		"erlich": {roomCard(2, "r1", thread.RoomModerator)}, "dinesh": {roomCard(2, "r1", thread.RoomParty)}, "gilfoyle": {roomCard(2, "r1", thread.RoomParty)},
	}}
	for persona, want := range map[string][]string{
		"erlich": {thread.ItemRoom}, "dinesh": {thread.ItemRoom}, "gilfoyle": {thread.ItemRoom}, "laurie": nil, "richard": nil,
	} {
		r := newRig(t)
		r.svc.WithRooms(rooms)

		view, err := r.svc.Thread(t.Context(), persona)

		require.NoError(t, err, persona)
		require.Equal(t, want, kinds(view.Items), persona)
	}
	require.NotEmpty(t, rooms.asked)
}

func TestThread_ARoomCardKeepsItsRoleStateAndDecisionAndSitsBetweenTheMessagesByItsPlaceInTheLog(t *testing.T) {
	r := newRig(t)
	run1 := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	reader := fakeReader{
		runs:   []run.RunView{{ID: run1, PersonaID: "dinesh"}},
		events: map[string][]feed.Entry{run1: {said(1, run1, domain.RoleAssistant, "started"), said(5, run1, domain.RoleOwner, "what did you change?")}},
	}
	card := roomCard(3, "r1", thread.RoomParty)
	r.svc.WithReader(reader, reader).WithRooms(&fakeRooms{cards: map[domain.PersonaID][]thread.RoomCard{"dinesh": {card}}})

	view, err := r.svc.Thread(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Equal(t, []string{thread.ItemPersona, thread.ItemRoom, thread.ItemOwner}, kinds(view.Items))
	require.Equal(t, card, *view.Items[1].Room)
}

func TestThread_ARoomsFailureToReadFailsTheThreadInsteadOfShowingItWithoutTheCard(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(&fakeRooms{err: context.DeadlineExceeded})

	_, err := r.svc.Thread(t.Context(), "dinesh")

	require.ErrorIs(t, err, context.DeadlineExceeded)
}
