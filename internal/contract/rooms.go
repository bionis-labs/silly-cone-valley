package contract

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

const (
	roomPartyA    = domain.PersonaID("dinesh")
	roomPartyB    = domain.PersonaID("gilfoyle")
	roomModerator = domain.PersonaID("erlich")
)

func Rooms(t *testing.T, newStore StoreFactory) {
	t.Helper()
	cases := map[string]func(*testing.T, StoreFactory){
		"a room survives storage in every state it can reach":                               roomsRoundTrip,
		"opening one id twice writes one event and answers the room that exists":            roomOpensOnce,
		"updating a room is one atomic step and a refusal changes nothing":                  roomUpdateIsAtomic,
		"updates racing on one room let exactly one win":                                    roomUpdatesDoNotRace,
		"a record id set with no event is kept and appends nothing":                         roomRecordNeedsNoEvent,
		"rooms list in the order they opened, by task, goal and state":                      roomsAreFiltered,
		"room history holds only that room's events, after a cursor, up to a limit":         roomHistoryScopes,
		"a room that does not exist is not found":                                           roomNotFound,
		"a room keeps whether it opened conversing or escalated, and the store counts them": roomKeepsHowItOpened,
		"a list says the sequence it was read at, with the rooms of that read":              roomsSaySequence,
		"an update cannot change which room it is":                                          roomUpdateKeepsItsId,
		"an old merge failure without conflicts reads as no conflict, a new one keeps":      mergeConflictsRoundTrip,
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) { run(t, newStore) })
	}
}

func roomTrigger(task string, attempt int) domain.RoomTrigger {
	return domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: domain.TaskID(task), GoalID: sampleGoalID, ProjectID: sampleProjectID, Attempt: attempt}
}

func openingOf(t *testing.T, trigger domain.RoomTrigger, topic string) domain.RoomOpening {
	t.Helper()
	id, derived := trigger.DerivedID()
	if !derived {
		id = domain.RoomID("6d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")
	}
	parsed, err := domain.ParseRoomTopic(topic)
	require.NoError(t, err)
	facts, err := domain.ParseRoomFacts("The reviewer asked for tests twice. Résumé: \"quoted\" <tag>")
	require.NoError(t, err)
	return domain.RoomOpening{ID: id, Trigger: trigger, Parties: [2]domain.PersonaID{roomPartyA, roomPartyB}, Moderator: roomModerator, Topic: parsed, Facts: facts}
}

func newRoom(t *testing.T, trigger domain.RoomTrigger) (domain.Room, []domain.Event) {
	t.Helper()
	r, events, err := domain.OpenRoom(openingOf(t, trigger, "Review ping-pong on Rate limit: tests"), sampleAt)
	require.NoError(t, err)
	return r, events
}

func playTurns(t *testing.T, r domain.Room, turns ...int) (domain.Room, []domain.Event) {
	t.Helper()
	var all []domain.Event
	for _, turn := range turns {
		var events []domain.Event
		var err error
		run := domain.RunID("run-" + strconv.Itoa(turn))
		switch turn {
		case 1, 5:
			r, events, err = r.Say(domain.RoomSay{Turn: turn, Persona: roomPartyA, Run: run, Stance: domain.RoomStancePropose, Text: "Add the missing test. Résumé: \"quoted\" <tag>", Refs: []string{"a.go:3", "b.go:9"}}, sampleAt)
		case 2, 4:
			r, events, err = r.Say(domain.RoomSay{Turn: turn, Persona: roomPartyB, Run: run, Stance: domain.RoomStanceSupport, Text: "The test is still missing."}, sampleAt)
		case 3:
			r, events, err = r.Moderate(domain.RoomModeration{Turn: 3, Persona: roomModerator, Run: run, Action: domain.RoomActionSummary, Text: "Both want a test."}, sampleAt)
		case 6:
			r, events, err = r.Moderate(domain.RoomModeration{Turn: 6, Persona: roomModerator, Run: run, Action: domain.RoomActionPropose, Text: "Add the test.", Rationale: "Both asked for it."}, sampleAt)
		case 7:
			r, events, err = r.Say(domain.RoomSay{Turn: 7, Persona: roomPartyA, Run: run, Stance: domain.RoomStanceAgree, Text: "Agreed."}, sampleAt)
		case 8:
			r, events, err = r.Say(domain.RoomSay{Turn: 8, Persona: roomPartyB, Name: "Gilfoyle", Run: run, Stance: domain.RoomStanceObject, Text: "It breaks the scope."}, sampleAt)
		case 9:
			r, events, err = r.Say(domain.RoomSay{Turn: 8, Persona: roomPartyB, Run: run, Stance: domain.RoomStanceAgree, Text: "Agreed."}, sampleAt)
		}
		require.NoError(t, err, "turn %d", turn)
		all = append(all, events...)
	}
	return r, all
}

func must[T any](t *testing.T) func(T, []domain.Event, error) (T, []domain.Event) {
	return func(v T, events []domain.Event, err error) (T, []domain.Event) {
		t.Helper()
		require.NoError(t, err)
		return v, events
	}
}

type roomStory struct {
	name   string
	opened domain.Room
	first  []domain.Event
	rest   []domain.Event
	final  domain.Room
}

func roomStories(t *testing.T) []roomStory {
	t.Helper()
	step := must[domain.Room](t)
	var stories []roomStory
	addOpened := func(name string, opened domain.Room, first []domain.Event, play func(domain.Room) (domain.Room, []domain.Event)) {
		final, rest := play(opened)
		stories = append(stories, roomStory{name, opened, first, rest, final})
	}
	add := func(name string, trigger domain.RoomTrigger, play func(domain.Room) (domain.Room, []domain.Event)) {
		opened, first := newRoom(t, trigger)
		addOpened(name, opened, first, play)
	}
	ownerClose := func(r domain.Room) (domain.Room, []domain.Event) {
		return step(r.Close(domain.RoomByOwner, "you closed the war room", sampleAt))
	}
	escalatedAtOpen, escalatedEvents, err := domain.OpenRoomEscalated(openingOf(t, roomTrigger(sampleTaskID, 5), "Review ping-pong on Rate limit: tests"), "This goal already had 3 war rooms.", sampleAt)
	require.NoError(t, err)
	addOpened("opened escalated, then closed by the owner", escalatedAtOpen, escalatedEvents, ownerClose)
	add("opened conversing, closed by the owner before turn 1", roomTrigger(sampleTaskID, 5), ownerClose)
	add("an agreement, recorded, overruled by the owner, the overrule recorded", roomTrigger(sampleTaskID2, 5), func(r domain.Room) (domain.Room, []domain.Event) {
		r, said := playTurns(t, r, 1, 2, 3, 4, 5, 6, 7, 9)
		r, err := r.Recorded(sampleAt, "decisions/2026-11-30-war-room")
		require.NoError(t, err)
		r, overruled := step(r.Decide("Do the other thing.", sampleAt.Add(time.Hour)))
		r, err = r.Recorded(sampleAt.Add(time.Hour), "decisions/2026-11-30-war-room-overrule")
		require.NoError(t, err)
		require.Equal(t, "decisions/2026-11-30-war-room", r.Decision().Replaces)
		return r, append(said, overruled...)
	})
	add("open, nothing said", roomTrigger(sampleTaskID, 2), func(r domain.Room) (domain.Room, []domain.Event) { return r, nil })
	add("mid-conversation with an owner post and a failed turn", roomTrigger(sampleTaskID, 3), func(r domain.Room) (domain.Room, []domain.Event) {
		r, said := playTurns(t, r, 1, 2)
		r, posted := step(r.Post("Do not touch the scheduler. Résumé: \"quoted\"", sampleAt))
		r, failed := step(r.FailTurn(3, "run-3", "ended without its tool call", "Erlich", sampleAt))
		return r, append(append(said, posted...), failed...)
	})
	add("deciding", roomTrigger(sampleTaskID, 4), func(r domain.Room) (domain.Room, []domain.Event) {
		return playTurns(t, r, 1, 2, 3, 4, 5, 6)
	})
	add("decided by an objection that escalated", roomTrigger(sampleTaskID2, 2), func(r domain.Room) (domain.Room, []domain.Event) {
		return playTurns(t, r, 1, 2, 3, 4, 5, 6, 8)
	})
	add("decided by the owner after an escalation, then recorded", roomTrigger(sampleTaskID2, 3), func(r domain.Room) (domain.Room, []domain.Event) {
		r, said := playTurns(t, r, 1, 2, 3, 4, 5, 6, 8)
		r, decided := step(r.Decide("Use the shared fixture.", sampleAt.Add(time.Hour)))
		recorded, err := r.Recorded(sampleAt.Add(time.Hour), "decisions/2026-11-30-war-room")
		require.NoError(t, err)
		return recorded, append(said, decided...)
	})
	add("closed by the engine", roomTrigger(sampleTaskID2, 4), func(r domain.Room) (domain.Room, []domain.Event) {
		return step(r.Close(domain.RoomByEngine, "the task was cancelled", sampleAt))
	})
	return stories
}

func roomsRoundTrip(t *testing.T, newStore StoreFactory) {
	for _, story := range roomStories(t) {
		s := newStore(t)

		_, opened, err := s.OpenRoom(t.Context(), story.opened, story.first...)
		require.NoError(t, err, story.name)
		require.True(t, opened, story.name)
		_, err = s.UpdateRoom(t.Context(), story.opened.ID(), func(domain.Room) (domain.Room, []domain.Event, error) { return story.final, story.rest, nil })
		require.NoError(t, err, story.name)

		got, err := s.GetRoom(t.Context(), story.opened.ID())

		require.NoError(t, err, story.name)
		require.Equal(t, story.final, got, story.name)
		entries, err := s.After(t.Context(), 0, 100)
		require.NoError(t, err)
		want := append(append([]domain.Event{}, story.first...), story.rest...)
		require.Len(t, entries, len(want), story.name)
		for i, e := range want {
			require.Equal(t, e, entries[i].Event, story.name)
		}
	}
}

func ownerRoomOf(t *testing.T) domain.Room {
	t.Helper()
	r, _, err := domain.OpenRoom(openingOf(t, domain.RoomTrigger{Kind: domain.RoomTriggerOwner}, "Tabs or spaces"), sampleAt)
	require.NoError(t, err)
	return r
}

func roomOpensOnce(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, firstEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	second, secondEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	second, _ = must[domain.Room](t)(second.Post("a later word", sampleAt))

	stored, opened, err := s.OpenRoom(t.Context(), first, firstEvents...)
	require.NoError(t, err)
	require.True(t, opened)
	require.Equal(t, first, stored)
	answered, opened, err := s.OpenRoom(t.Context(), second, secondEvents...)

	require.NoError(t, err)
	require.False(t, opened)
	require.Equal(t, first, answered, "the room that exists is answered, not the one offered")
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	rooms, err := s.Rooms(t.Context(), room.Filter{})
	require.NoError(t, err)
	require.Len(t, rooms.Rooms, 1)
}

func roomUpdateIsAtomic(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err := s.OpenRoom(t.Context(), r, events...)
	require.NoError(t, err)

	got, err := s.UpdateRoom(t.Context(), r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
		return current.Say(domain.RoomSay{Turn: 2, Persona: roomPartyB, Stance: domain.RoomStanceSupport, Text: "out of turn"}, sampleAt)
	})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, r, got)
	stored, err := s.GetRoom(t.Context(), r.ID())
	require.NoError(t, err)
	require.Equal(t, r, stored)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)

	next, err := s.UpdateRoom(t.Context(), r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
		return current.Say(domain.RoomSay{Turn: 1, Persona: roomPartyA, Stance: domain.RoomStancePropose, Text: "in turn"}, sampleAt)
	})
	require.NoError(t, err)
	require.Len(t, next.Said(), 1)
	entries, err = s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func roomUpdatesDoNotRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err := s.OpenRoom(t.Context(), r, events...)
	require.NoError(t, err)
	const racers = 8
	results := make(chan error, racers)
	var wg sync.WaitGroup
	for range racers {
		wg.Go(func() {
			_, err := s.UpdateRoom(t.Context(), r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
				return current.Escalate("a breaker stopped a turn", sampleAt)
			})
			results <- err
		})
	}
	wg.Wait()
	close(results)

	won := 0
	for err := range results {
		if err == nil {
			won++
			continue
		}
		require.ErrorIs(t, err, domain.ErrConflict)
	}
	require.Equal(t, 1, won)
	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func roomRecordNeedsNoEvent(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	r, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	r, said := playTurns(t, r, 1, 2, 3, 4, 5, 6, 7)
	r, _ = must[domain.Room](t)(r.Say(domain.RoomSay{Turn: 8, Persona: roomPartyB, Stance: domain.RoomStanceAgree, Text: "Agreed."}, sampleAt))
	_, _, err := s.OpenRoom(t.Context(), r, append(events, said...)...)
	require.NoError(t, err)
	before, err := s.After(t.Context(), 0, 100)
	require.NoError(t, err)

	recorded, err := s.UpdateRoom(t.Context(), r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
		next, err := current.Recorded(sampleAt, "decisions/2026-11-30-war-room")
		return next, nil, err
	})

	require.NoError(t, err)
	got, err := s.GetRoom(t.Context(), r.ID())
	require.NoError(t, err)
	require.Equal(t, recorded, got)
	require.Equal(t, "decisions/2026-11-30-war-room", got.Decision().Record)
	after, err := s.After(t.Context(), 0, 100)
	require.NoError(t, err)
	require.Len(t, after, len(before))
}

func roomsAreFiltered(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, aEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	b, bEvents := newRoom(t, roomTrigger(sampleTaskID2, 2))
	b, _ = must[domain.Room](t)(b.Escalate("why", sampleAt))
	c, cEvents := newRoom(t, roomTrigger(sampleTaskID, 3))
	owner := ownerRoomOf(t)
	for _, r := range []struct {
		room   domain.Room
		events []domain.Event
	}{{a, aEvents}, {b, bEvents}, {c, cEvents}, {owner, nil}} {
		_, _, err := s.OpenRoom(t.Context(), r.room, r.events...)
		require.NoError(t, err)
	}
	otherGoal := roomTrigger(sampleTaskID, 4)
	otherGoal.GoalID = "9c1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99"
	d, dEvents := newRoom(t, otherGoal)
	_, _, err := s.OpenRoom(t.Context(), d, dEvents...)
	require.NoError(t, err)

	cases := []struct {
		name   string
		filter room.Filter
		want   []domain.Room
	}{
		{"everything, in opening order", room.Filter{}, []domain.Room{a, b, c, owner, d}},
		{"one task", room.Filter{Task: sampleTaskID}, []domain.Room{a, c, d}},
		{"one goal", room.Filter{Goal: sampleGoalID}, []domain.Room{a, b, c}},
		{"one task of one goal", room.Filter{Task: sampleTaskID, Goal: sampleGoalID}, []domain.Room{a, c}},
		{"one state", room.Filter{States: []domain.RoomState{domain.RoomStateEscalated}}, []domain.Room{b}},
		{"two states", room.Filter{States: []domain.RoomState{domain.RoomStateEscalated, domain.RoomStateOpen}}, []domain.Room{a, b, c, owner, d}},
		{"a task with no room", room.Filter{Task: "7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a99"}, nil},
	}
	for _, c := range cases {
		got, err := s.Rooms(t.Context(), c.filter)

		require.NoError(t, err, c.name)
		require.Equal(t, c.want, got.Rooms, c.name)
	}
}

func roomHistoryScopes(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, aEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	b, bEvents := newRoom(t, roomTrigger(sampleTaskID2, 2))
	_, _, err := s.OpenRoom(t.Context(), a, aEvents...)
	require.NoError(t, err)
	_, _, err = s.OpenRoom(t.Context(), b, bEvents...)
	require.NoError(t, err)
	grown, said := playTurns(t, a, 1, 2, 3)
	_, err = s.UpdateRoom(t.Context(), a.ID(), func(domain.Room) (domain.Room, []domain.Event, error) { return grown, said, nil })
	require.NoError(t, err)

	all, err := s.RoomHistory(t.Context(), a.ID(), 0, 10)
	require.NoError(t, err)
	require.Len(t, all, 4)
	for _, e := range all {
		id, ok := domain.RoomOf(e.Event)
		require.True(t, ok)
		require.Equal(t, a.ID(), id)
	}
	after, err := s.RoomHistory(t.Context(), a.ID(), all[1].Seq, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{all[2], all[3]}, after)
	limited, err := s.RoomHistory(t.Context(), a.ID(), 0, 2)
	require.NoError(t, err)
	require.Equal(t, all[:2], limited)
	none, err := s.RoomHistory(t.Context(), a.ID(), 0, 0)
	require.NoError(t, err)
	require.Empty(t, none)
}

func roomNotFound(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	missing := domain.RoomID("6d1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b")

	_, err := s.GetRoom(t.Context(), missing)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = s.UpdateRoom(t.Context(), missing, func(r domain.Room) (domain.Room, []domain.Event, error) { return r, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
	history, err := s.RoomHistory(t.Context(), missing, 0, 10)
	require.NoError(t, err)
	require.Empty(t, history)
}

func mergeConflictsRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	w := newWork(t)
	seedProject(t, s, w)
	scope := domain.TaskScope{TaskID: sampleTaskID}
	oldShape := domain.TaskMergeFailed{TaskScope: scope, Root: "repo", Report: "the branch moved", Base: sampleTree, At: sampleAt}
	conflicted := domain.TaskMergeFailed{TaskScope: scope, Root: "repo", Report: "conflict", Conflicts: []string{"a.go", "b/c.go"}, Base: sampleTree, At: sampleAt}
	require.NoError(t, s.SaveTask(t.Context(), w.task(t, taskOne), oldShape, conflicted))

	got, err := s.After(t.Context(), 0, 10)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{oldShape, conflicted}, []domain.Event{got[len(got)-2].Event, got[len(got)-1].Event})
	require.Empty(t, got[len(got)-2].Event.(domain.TaskMergeFailed).Conflicts)
	require.True(t, domain.ConflictStreak([]domain.Event{conflicted}, []string{"a.go"}))
	require.False(t, domain.ConflictStreak([]domain.Event{oldShape}, []string{"a.go"}))
}

func roomKeepsHowItOpened(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	conversing, conversingEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	escalated, escalatedEvents, err := domain.OpenRoomEscalated(openingOf(t, roomTrigger(sampleTaskID, 3), "Review ping-pong on Rate limit: tests"), "A repeat goes to you.", sampleAt)
	require.NoError(t, err)
	owner := ownerRoomOf(t)
	for _, r := range []struct {
		room   domain.Room
		events []domain.Event
	}{{conversing, conversingEvents}, {escalated, escalatedEvents}, {owner, nil}} {
		_, _, err := s.OpenRoom(t.Context(), r.room, r.events...)
		require.NoError(t, err)
	}
	for _, id := range []domain.RoomID{conversing.ID(), escalated.ID()} {
		_, err := s.UpdateRoom(t.Context(), id, func(r domain.Room) (domain.Room, []domain.Event, error) {
			return r.Close(domain.RoomByOwner, "you closed the war room", sampleAt)
		})
		require.NoError(t, err)
	}

	gotConversing, err := s.GetRoom(t.Context(), conversing.ID())
	require.NoError(t, err)
	gotEscalated, err := s.GetRoom(t.Context(), escalated.ID())
	require.NoError(t, err)
	counted, err := s.Rooms(t.Context(), room.Filter{Goal: sampleGoalID, Conversed: true})
	require.NoError(t, err)
	everything, err := s.Rooms(t.Context(), room.Filter{Conversed: true})
	require.NoError(t, err)

	require.True(t, gotConversing.Conversed())
	require.False(t, gotEscalated.Conversed())
	require.Equal(t, domain.RoomStateClosed, gotEscalated.State())
	require.Len(t, counted.Rooms, 1)
	require.Equal(t, conversing.ID(), counted.Rooms[0].ID())
	require.Len(t, everything.Rooms, 2, "an owner room conversed too, and it has no goal to count against")
}

func roomUpdateKeepsItsId(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, firstEvents := newRoom(t, roomTrigger(sampleTaskID, 2))
	other, _ := newRoom(t, roomTrigger(sampleTaskID, 3))
	_, _, err := s.OpenRoom(t.Context(), first, firstEvents...)
	require.NoError(t, err)

	_, err = s.UpdateRoom(t.Context(), first.ID(), func(domain.Room) (domain.Room, []domain.Event, error) { return other, nil, nil })

	require.ErrorIs(t, err, domain.ErrConflict)
	stored, err := s.GetRoom(t.Context(), first.ID())
	require.NoError(t, err)
	require.Equal(t, first, stored)
	_, err = s.GetRoom(t.Context(), other.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func roomsSaySequence(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	empty, err := s.Rooms(t.Context(), room.Filter{})
	require.NoError(t, err)
	require.Zero(t, empty.AsOf)
	require.Empty(t, empty.Rooms)
	r, events := newRoom(t, roomTrigger(sampleTaskID, 2))
	_, _, err = s.OpenRoom(t.Context(), r, events...)
	require.NoError(t, err)

	opened, err := s.Rooms(t.Context(), room.Filter{})
	require.NoError(t, err)
	require.Equal(t, uint64(len(events)), opened.AsOf)
	_, err = s.UpdateRoom(t.Context(), r.ID(), func(r domain.Room) (domain.Room, []domain.Event, error) { return r.Post("a word", sampleAt) })
	require.NoError(t, err)

	posted, err := s.Rooms(t.Context(), room.Filter{States: []domain.RoomState{domain.RoomStateClosed}})
	require.NoError(t, err)
	require.Equal(t, opened.AsOf+1, posted.AsOf, "the sequence is the log's, whichever rooms the filter keeps")
	require.Empty(t, posted.Rooms)
}
