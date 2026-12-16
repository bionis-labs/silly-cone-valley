package schedule_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

func heldBy(hold domain.RoomHold, t schedule.Task) schedule.Task {
	t.Room = hold
	return t
}

func reasonsOf(s schedule.Snapshot) map[domain.TaskID]schedule.Reason {
	return schedule.Reasons(s, limits())
}

func team(names ...string) []schedule.Persona {
	out := builders(names...)
	for i := range out {
		out[i].Name = string(out[i].ID)
	}
	return out
}

func stuck(name string) schedule.Task {
	t := in(domain.TaskStateChangesRequested, worked("dinesh", ready(name)))
	t.Attempts = 2
	return t
}

func TestDecide_ATaskHeldByAnOpenRoomWaitsAndIsNotANeed(t *testing.T) {
	s := snapshot(team("dinesh", "bighead"), heldBy(domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "in a war room: Review ping-pong on a: tests"}, stuck("a")))

	require.Empty(t, starts(s))
	require.Equal(t, schedule.Reason{Text: "in a war room: Review ping-pong on a: tests"}, reasonsOf(s)["a"])
}

func TestDecide_TheRoomsHoldIsReadBeforeTheBlockerAndTheAttemptChecks(t *testing.T) {
	blocked := stuck("a")
	blocked.Blocker = "the other task contradicts this one"
	blocked.Attempts = 3

	s := snapshot(team("dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "in a war room: x"}, blocked))

	require.Equal(t, schedule.Reason{Text: "in a war room: x"}, reasonsOf(s)["a"], "neither the block nor the used attempts are what the owner sees while the room talks")
}

func TestDecide_AnEscalatedRoomAndARoomTheOwnerClosedAreNeedsWithTheRoomsReason(t *testing.T) {
	for _, reason := range []string{"needs you: Gilfoyle objected: no", "needs you: you closed the war room"} {
		s := snapshot(team("dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldNeed, Reason: reason}, stuck("a")))

		require.Empty(t, starts(s))
		require.Equal(t, schedule.Reason{Text: reason, NeedsYou: true}, reasonsOf(s)["a"])
	}
}

func TestDecide_AnEngineStopOutranksARoomsHold(t *testing.T) {
	stopped := stuck("a")
	stopped.Blocker = domain.StopPrefix + "a circuit breaker stopped the run"

	s := snapshot(team("dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldWait, Reason: "in a war room: x"}, stopped))

	require.True(t, reasonsOf(s)["a"].NeedsYou)
}

func TestDecide_ADecidedRoomStartsABlockedTaskOnPartyA(t *testing.T) {
	blocked := stuck("a")
	blocked.Blocker = "the other task contradicts this one"

	s := snapshot(team("bighead", "dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldResume, Persona: "dinesh"}, blocked))

	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestDecide_AnAgreementStaysInsideTheAttemptsAndTheOwnersDecisionGoesPastThem(t *testing.T) {
	used := stuck("a")
	used.Attempts = 3

	agreed := snapshot(team("dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldResume, Persona: "dinesh"}, used))
	decided := snapshot(team("dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldResume, Persona: "dinesh", PastAttempts: true}, used))

	require.Empty(t, starts(agreed))
	require.True(t, reasonsOf(agreed)["a"].NeedsYou)
	require.Equal(t, []string{"a>dinesh"}, starts(decided))
}

func TestDecide_ADecidedTaskWaitsForItsOwnPersonaAndNeverGoesToAnotherBuilder(t *testing.T) {
	for _, kind := range []domain.RoomHoldKind{domain.RoomHoldResume, domain.RoomHoldBound} {
		s := snapshot([]schedule.Persona{busy(schedule.Persona{ID: "dinesh", Name: "Dinesh", Role: domain.RoleBuilder}), {ID: "bighead", Name: "Big Head", Role: domain.RoleBuilder}},
			heldBy(domain.RoomHold{Kind: kind, Persona: "dinesh"}, stuck("a")))

		require.Empty(t, starts(s), string(kind))
		require.Equal(t, schedule.Reason{Text: "waiting for Dinesh, who was in the war room"}, reasonsOf(s)["a"], string(kind))
	}
}

func TestDecide_ATaskBoundToAPersonaWhoIsGoneStillNamesWhoItWaitsFor(t *testing.T) {
	s := snapshot(team("bighead"), heldBy(domain.RoomHold{Kind: domain.RoomHoldBound, Persona: "dinesh"}, stuck("a")))

	require.Empty(t, starts(s))
	require.Equal(t, "waiting for dinesh, who was in the war room", reasonsOf(s)["a"].Text)
}

func TestDecide_ABoundTaskThatIsReadyStartsOnItsPersonaWhenTheyAreIdle(t *testing.T) {
	s := snapshot(team("bighead", "dinesh"), heldBy(domain.RoomHold{Kind: domain.RoomHoldBound, Persona: "dinesh"}, stuck("a")))

	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

func TestDecide_AWaitingRoomReservesASlotNextToReviewsAndPlanning(t *testing.T) {
	s := snapshot(team("dinesh"), ready("a"))
	s.LiveRuns, s.WaitingRooms = 3, 1

	require.Empty(t, starts(s))
	require.Equal(t, "all 4 slots are busy", reasonsOf(s)["a"].Text)

	s.WaitingRooms = 0
	require.Equal(t, []string{"a>dinesh"}, starts(s))
}

type roomsOfTests struct {
	store interface {
		Rooms(ctx context.Context, f room.Filter) (room.Snapshot, error)
	}
	turning    map[domain.RoomID]bool
	failLive   *atomic.Bool
	failByTask *atomic.Bool
}

func (f roomsOfTests) Find(ctx context.Context, filter room.Filter) (room.Snapshot, error) {
	if filter.Task == "" && f.failLive != nil && f.failLive.Load() || filter.Task != "" && f.failByTask != nil && f.failByTask.Load() {
		return room.Snapshot{}, errors.New("the store is down")
	}
	return f.store.Rooms(ctx, filter)
}

func (f roomsOfTests) Turning(id domain.RoomID) bool { return f.turning[id] }

func (r *rig) openRoomFor(id domain.TaskID, parties [2]domain.PersonaID, decide func(domain.Room) domain.Room) domain.Room {
	r.t.Helper()
	current, err := r.store.GetTask(r.t.Context(), id)
	require.NoError(r.t, err)
	trigger := domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: id, GoalID: r.goal, ProjectID: r.project, Attempt: current.Attempts()}
	roomID, _ := trigger.DerivedID()
	topic, err := domain.ParseRoomTopic("Review ping-pong on t: tests")
	require.NoError(r.t, err)
	opened, events, err := domain.OpenRoom(domain.RoomOpening{ID: roomID, Trigger: trigger, Parties: parties, Moderator: "erlich", Topic: topic}, r.clock.Now())
	require.NoError(r.t, err)
	if decide != nil {
		opened = decide(opened)
	}
	_, _, err = r.store.OpenRoom(r.t.Context(), opened, events...)
	require.NoError(r.t, err)
	return opened
}

func ownerDecided(t *testing.T) func(domain.Room) domain.Room {
	return func(r domain.Room) domain.Room {
		decided, _, err := r.Decide("Use the shared helper.", time.Now())
		require.NoError(t, err)
		return decided
	}
}

func TestService_ADecidedRoomStartsTheTaskOnPartyAEvenWhenAnotherBuilderIsIdle(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.release(a)
	r.openRoomFor(a, [2]domain.PersonaID{"dinesh", "gilfoyle"}, ownerDecided(t))

	r.svc.Start()

	r.awaitStarted(1)
	require.Equal(t, []call{{a.String(), "dinesh"}}, r.starter.started())
}

func TestService_ADecidedTaskWhoseBuilderIsBusyWaitsAndNamesThem(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	a := r.goalTask("a")
	r.activate(a, "dinesh")
	r.release(a)
	other := r.goalTask("other")
	r.activate(other, "dinesh")
	r.openRoomFor(a, [2]domain.PersonaID{"dinesh", "gilfoyle"}, ownerDecided(t))

	reasons := r.svc.Waiting(t.Context())

	require.Equal(t, "waiting for Dinesh, who was in the war room", reasons[a])
}

func TestService_AnOpenRoomHoldsItsTaskAndKeepsItsPartyFromNewTasks(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	held := r.goalTask("held")
	r.activate(held, "dinesh")
	r.release(held)
	free := r.goalTask("free")
	r.openRoomFor(held, [2]domain.PersonaID{"dinesh", "gilfoyle"}, nil)

	r.svc.Start()

	r.awaitStarted(1)
	require.Equal(t, []string{free.String()}, r.started())
	require.NotEqual(t, "dinesh", r.starter.started()[0].persona, "a party with a task role takes no new task while its room is open")
	require.Equal(t, "in a war room: Review ping-pong on t: tests", r.svc.Waiting(t.Context())[held])
}

func TestService_TheOwnersPermissionCoversTheResumedRunAndOneRetryAndNoMore(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	a := r.goalTask("a")
	for range 2 {
		r.activate(a, "dinesh")
		r.release(a)
	}
	r.openRoomFor(a, [2]domain.PersonaID{"dinesh", "gilfoyle"}, ownerDecided(t))
	reason := func() schedule.Reason { return r.svc.Reasons(t.Context())[a] }

	require.True(t, reason().IsZero(), "attempts 2 of 3, the decision resumes it")
	r.activate(a, "dinesh")
	r.release(a)
	require.True(t, reason().IsZero(), "the resumed run was attempt 3 and failed: the one retry is allowed past the three")
	r.activate(a, "dinesh")
	r.release(a)
	require.Equal(t, schedule.Reason{Text: "needs you: it has used its 3 attempts", NeedsYou: true}, reason(), "the retry failed too: the owner decides again")
}

func TestService_AWaitingRoomTakesASlotFromBuilders(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	held := r.goalTask("held")
	r.activate(held, "dinesh")
	r.release(held)
	free := r.goalTask("free")
	r.openRoomFor(held, [2]domain.PersonaID{"dinesh", "gilfoyle"}, nil)
	r.runs.set(func(f *fakeRuns) { f.live.Count, f.live.Limit = 3, 4 })

	waiting := r.svc.Waiting(t.Context())

	require.Equal(t, "all 4 slots are busy", waiting[free], "the room is waiting for its turn and keeps one of the four slots")
	require.Empty(t, r.started())
}

func TestService_WhenTheOpenRoomsCannotBeReadNothingStartsInsteadOfStartingWithoutTheirSlotsAndBusyParties(t *testing.T) {
	r := newRig(t)
	var failLive atomic.Bool
	r.svc.WithRooms(roomsOfTests{store: r.store, failLive: &failLive})
	free := r.goalTask("free")
	failLive.Store(true)

	r.svc.Start()
	r.svc.Kick()
	eventually.Until(t, func() bool { return r.svc.Idle() }, 5*time.Second, 5*time.Millisecond, "the pass ends")
	require.Empty(t, r.started())
	require.Equal(t, "the war rooms could not be read, trying again", r.svc.Waiting(t.Context())[free], "every startable task says why it waits")

	failLive.Store(false)
	r.svc.Kick()
	r.awaitStarted(1)
	require.Equal(t, []string{free.String()}, r.started())
}

func TestService_ATaskWhoseRoomsCannotBeReadWaitsAndThenNeedsTheOwner(t *testing.T) {
	r := newRig(t)
	var failByTask atomic.Bool
	r.svc.WithRooms(roomsOfTests{store: r.store, failByTask: &failByTask})
	held := r.goalTask("held")
	failByTask.Store(true)

	first := r.svc.Reasons(t.Context())[held]
	r.clock.advance(time.Minute)
	stillWaiting := r.svc.Reasons(t.Context())[held]
	r.clock.advance(2 * time.Minute)
	later := r.svc.Reasons(t.Context())[held]

	require.Equal(t, schedule.Reason{Text: "its war rooms could not be read, trying again"}, first)
	require.Equal(t, first, stillWaiting)
	require.Equal(t, schedule.Reason{Text: "needs you: its war rooms could not be read", NeedsYou: true}, later)
	failByTask.Store(false)
	require.NotContains(t, r.svc.Reasons(t.Context())[held].Text, "could not be read", "a read that works clears it")
	failByTask.Store(true)
	require.False(t, r.svc.Reasons(t.Context())[held].NeedsYou, "and the clock starts again")
}

func TestService_AReviewerThatIsAPartyDoesNotKeepBuildersFromTheirTasks(t *testing.T) {
	r := newRig(t)
	r.svc.WithRooms(roomsOfTests{store: r.store})
	held := r.goalTask("held")
	r.activate(held, "dinesh")
	r.release(held)
	free := r.goalTask("free")
	r.openRoomFor(held, [2]domain.PersonaID{"dinesh", "gilfoyle"}, nil)

	r.svc.Start()

	r.awaitStarted(1)
	require.Equal(t, []string{free.String()}, r.started())
}

func TestDecide_ABoundTaskKeepsTheOwnersPermissionToUseMoreAttemptsButNotToIgnoreABlock(t *testing.T) {
	used := stuck("a")
	used.Attempts = 4
	permitted := heldBy(domain.RoomHold{Kind: domain.RoomHoldBound, Persona: "dinesh", PastAttempts: true}, used)
	agreed := heldBy(domain.RoomHold{Kind: domain.RoomHoldBound, Persona: "dinesh"}, used)
	blocked := permitted
	blocked.Blocker = "the other task contradicts this one"

	require.Equal(t, []string{"a>dinesh"}, starts(snapshot(team("dinesh"), permitted)))
	require.Empty(t, starts(snapshot(team("dinesh"), agreed)))
	require.True(t, reasonsOf(snapshot(team("dinesh"), agreed))["a"].NeedsYou)
	require.Empty(t, starts(snapshot(team("dinesh"), blocked)))
	require.Equal(t, "needs you: the builder reported a block", reasonsOf(snapshot(team("dinesh"), blocked))["a"].Text)
}
