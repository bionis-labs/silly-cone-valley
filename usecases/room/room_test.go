package room_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func count(names []string, name string) int {
	return len(slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n != name }))
}

func TestRoom_AnOwnerRoomRunsEightTurnsAndAnAgreementDecidesIt(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)

	view := r.open("Which helper do we share?")
	decided := r.await(view.ID, "decided")

	require.Equal(t, "engine", decided.Decision.By)
	require.Equal(t, "Use the shared helper.", decided.Decision.Text)
	names := r.eventNames(view.ID)
	require.Equal(t, 8, count(names, "room.said"))
	require.Equal(t, 1, count(names, "room.decided"))
	require.Equal(t, "room.opened", names[0])
	turns := r.runs.turnsStarted()
	slices.Sort(turns)
	require.Equal(t, []int{1, 2, 3, 4, 5, 6, 7, 8}, turns)
	tiers := map[int]domain.RoomTier{}
	for _, tr := range r.runs.runs() {
		tiers[turnOf(tr.Req.Folder)] = tr.Req.Tier
		require.True(t, strings.HasPrefix(tr.Req.Folder, room.FolderPrefix+view.ID+"-"), tr.Req.Folder)
		require.True(t, strings.HasPrefix(tr.Req.Prompt, room.PromptMarker))
	}
	require.Equal(t, domain.RoomTierFast, tiers[3])
	require.Equal(t, domain.RoomTierHost, tiers[6])
	require.Equal(t, domain.RoomTierRole, tiers[1])
	eventually.Until(t, func() bool { return len(r.announced()) == 1 }, 10*time.Second, time.Millisecond, "the decision is announced once")
	eventually.Until(t, func() bool {
		for _, tr := range r.runs.runs() {
			if !tr.Stopped || !tr.Closed {
				return false
			}
		}
		return true
	}, 10*time.Second, time.Millisecond, "every turn's run is stopped and closed")
	require.Equal(t, domain.RoomByEngine, r.announced()[0].Decision().By)
}

func TestRoom_AnObjectionInTheDecidingRoundSendsTheRoomToTheOwner(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 8 {
			_, _ = c.say("object", "This leaves the contract.")
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	escalated := r.await(view.ID, "escalated")

	require.Equal(t, "Gilfoyle objected: This leaves the contract.", escalated.Ending)
	require.Zero(t, count(r.eventNames(view.ID), "room.decided"))
	require.Empty(t, r.announced())
}

func TestRoom_TheSecondAnswerAfterAnObjectionIsTheRoomEndingAndNotAFailedTurn(t *testing.T) {
	r := newRig(t)
	sevenIn, objected := make(chan struct{}), make(chan struct{})
	var later error
	r.runs.setScript(func(c *call) {
		switch c.Turn {
		case 8:
			<-sevenIn
			_, _ = c.say("object", "No.")
			close(objected)
		case 7:
			close(sevenIn)
			<-objected
			_, later = c.say("agree", "Yes.")
		default:
			goodTurn(c)
		}
	})

	view := r.open("Which helper do we share?")
	r.await(view.ID, "escalated")

	eventually.Until(t, func() bool {
		return len(r.runs.runs()) == 8 && slices.ContainsFunc(r.runs.runs(), func(tr *turnRun) bool { return tr.Stopped && turnOf(tr.Req.Folder) == 7 })
	}, 10*time.Second, time.Millisecond, "the second answer's run is stopped")
	require.ErrorIs(t, later, domain.ErrConflict)
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_ALongStatementIsRefusedWithItsCountAndAGoodOneInTheSameRunIsKept(t *testing.T) {
	r := newRig(t)
	var refusal error
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			_, refusal = c.say("propose", words(151))
			_, _ = c.say("propose", words(60))
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.ErrorIs(t, refusal, domain.ErrInvalid)
	require.ErrorContains(t, refusal, "has 151 words and the limit is 150")
	first := r.said(view.ID)[0]
	require.Equal(t, 60, len(strings.Fields(first.Text)))
	require.Equal(t, 1, count1(r.runs.turnsStarted(), 1))
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func count1(turns []int, n int) int {
	return len(slices.DeleteFunc(slices.Clone(turns), func(t int) bool { return t != n }))
}

func TestRoom_ASilentTurnRunsOnceMoreAndASecondSilenceSendsTheRoomToTheOwner(t *testing.T) {
	t.Run("once", func(t *testing.T) {
		r := newRig(t)
		var tries int
		var mu sync.Mutex
		r.runs.setScript(func(c *call) {
			if c.Turn == 2 {
				mu.Lock()
				tries++
				first := tries == 1
				mu.Unlock()
				if first {
					c.endWithoutTool()
					return
				}
			}
			goodTurn(c)
		})

		view := r.open("Which helper do we share?")
		r.await(view.ID, "decided")

		require.Equal(t, 1, count(r.eventNames(view.ID), "room.turn_failed"))
		require.Equal(t, 2, count1(r.runs.turnsStarted(), 2))
	})
	t.Run("twice", func(t *testing.T) {
		r := newRig(t)
		r.runs.setScript(func(c *call) {
			if c.Turn == 2 {
				c.endWithoutTool()
				return
			}
			goodTurn(c)
		})

		view := r.open("Which helper do we share?")
		escalated := r.await(view.ID, "escalated")

		require.Equal(t, "Gilfoyle did not speak in turn 2 twice.", escalated.Ending)
		require.Equal(t, 2, count1(r.runs.turnsStarted(), 2))
		require.Equal(t, 2, count(r.eventNames(view.ID), "room.turn_failed"))
	})
}

func TestRoom_ABreakerStopEscalatesAtOnceWithItsReasonAndNeverRetries(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			c.r.svc.RunBreakerTripped(c.Req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerStop, Tool: "Read", Count: 8, Detail: "repeated the same call 8 times"})
			c.r.svc.RunEnded(c.Req.RunID, domain.OutcomeStopped)
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	escalated := r.await(view.ID, "escalated")

	require.Contains(t, escalated.Ending, "Dinesh was stopped by a circuit breaker in turn 1: repeated the same call 8 times")
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_ATurnWhoseRunIsSlowToDieAfterABreakerStopCannotStillSpeak(t *testing.T) {
	r := newRig(t)
	var late error
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			c.r.svc.RunBreakerTripped(c.Req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolFailure, Action: domain.BreakerStop, Detail: "5 identical tool calls failed or were refused in a row"})
			_, late = c.say("propose", "One more thing before I go.")
			c.r.svc.RunEnded(c.Req.RunID, domain.OutcomeStopped)
			return
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")
	escalated := r.await(view.ID, "escalated")

	require.ErrorIs(t, late, domain.ErrConflict)
	require.ErrorContains(t, late, "circuit breaker")
	require.Contains(t, escalated.Ending, "5 identical tool calls failed or were refused in a row")
	require.Empty(t, r.said(view.ID))
}

func TestRoom_ASteerFromABreakerDoesNotEndTheTurn(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			c.r.svc.RunBreakerTripped(c.Req.RunID, domain.BreakerTrip{Breaker: domain.BreakerToolLoop, Action: domain.BreakerSteer, Tool: "Read", Count: 5, Detail: "repeated"})
		}
		goodTurn(c)
	})

	view := r.open("Which helper do we share?")

	r.await(view.ID, "decided")
}

func TestRoom_ClosingTheRoomDuringATurnStopsItsRun(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)

	closed, err := r.svc.Close(t.Context(), view.ID)

	require.NoError(t, err)
	require.Equal(t, "closed", closed.State)
	require.Equal(t, "owner", closed.ClosedBy)
	require.True(t, r.runs.stopped(r.runs.runs()[0].Req.RunID))
	again, err := r.svc.Close(t.Context(), view.ID)
	require.NoError(t, err)
	require.Equal(t, closed.EndedAt, again.EndedAt)
	require.Equal(t, 1, count(r.eventNames(view.ID), "room.closed"))
	require.Equal(t, 1, len(r.runs.runs()), "no later turn ran")
}

func TestRoom_DecidingTheRoomDuringATurnStopsItsRunAndTheOwnersDecisionStands(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)

	decided, err := r.svc.Decide(t.Context(), view.ID, "Use the shared helper.")

	require.NoError(t, err)
	require.Equal(t, "decided", decided.State)
	require.Equal(t, "owner", decided.Decision.By)
	require.True(t, r.runs.stopped(r.runs.runs()[0].Req.RunID))
	require.Len(t, r.announced(), 1)
	require.Equal(t, domain.RoomByOwner, r.announced()[0].Decision().By)
	require.Equal(t, 1, len(r.runs.runs()))
	again, err := r.svc.Decide(t.Context(), view.ID, "Use the other helper.")
	require.NoError(t, err)
	require.Equal(t, "Use the other helper.", again.Decision.Text, "an overrule replaces the decision")
	require.Len(t, r.announced(), 2)
}

func TestRoom_AnEscalatedRoomTakesTheOwnersDecision(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 8 {
			_, _ = c.say("object", "No.")
			return
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.await(view.ID, "escalated")

	decided, err := r.svc.Decide(t.Context(), view.ID, "Use the shared helper.")

	require.NoError(t, err)
	require.Equal(t, "decided", decided.State)
	closed, err := r.svc.Close(t.Context(), view.ID)
	require.ErrorIs(t, err, domain.ErrConflict, "a decided room cannot be closed: %+v", closed)
}

func TestRoom_ADecidedOrClosedRoomRefusesTheMovesItCannotMake(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)
	_, err := r.svc.Close(t.Context(), view.ID)
	require.NoError(t, err)

	_, err = r.svc.Decide(t.Context(), view.ID, "Use the shared helper.")

	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = r.svc.Post(t.Context(), view.ID, "Still here.")
	require.NoError(t, err, "the owner may post in any room")
}

func TestRoom_APostAddsNoTurnAndTheNextPacketCarriesItAsBinding(t *testing.T) {
	r := newRig(t)
	release := make(chan struct{})
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			<-release
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)

	posted, err := r.svc.Post(t.Context(), view.ID, "Use the standard library only.")

	require.NoError(t, err)
	require.Equal(t, "owner", posted.Said[len(posted.Said)-1].Part)
	require.Equal(t, []int{1}, r.runs.turnsStarted(), "a post starts no run")
	close(release)
	r.await(view.ID, "decided")
	second := slices.IndexFunc(r.runs.runs(), func(tr *turnRun) bool { return turnOf(tr.Req.Folder) == 2 })
	require.Contains(t, r.runs.runs()[second].Req.Prompt, "The owner posted, and the post binds this room: \"Use the standard library only.\"")
	require.Equal(t, 8, count(r.eventNames(view.ID), "room.said")-1)
}

func (r *rig) clockCalls() int { return r.clock.Calls() }

func (r *rig) awaitCalls(n int) {
	r.t.Helper()
	eventually.Until(r.t, func() bool { return r.clockCalls() >= n }, 10*time.Second, time.Millisecond, "the code asks the clock again")
}

func TestRoom_ALaneThatPausesForThirtyMinutesInTheMiddleOfATurnDoesNotFailItAndTheTurnFinishesAfterwards(t *testing.T) {
	r := newRig(t)
	release := make(chan struct{})
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			<-release
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)
	r.awaitCalls(1)

	r.runs.setPaused(true)
	before := r.clockCalls()
	r.clock.Advance(30 * time.Minute)
	r.awaitCalls(before + 1)
	r.runs.setPaused(false)
	before = r.clockCalls()
	r.clock.Advance(time.Minute)
	r.awaitCalls(before + 1)
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	close(release)

	r.await(view.ID, "decided")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
	require.Equal(t, 1, count1(r.runs.turnsStarted(), 1))
}

func TestRoom_ATurnThatTakesHoursOfOpenLaneIsNotFailedAndFinishes(t *testing.T) {
	r := newRig(t)
	release := make(chan struct{})
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			<-release
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)
	r.awaitCalls(1)

	for range 10 {
		before := r.clockCalls()
		r.clock.Advance(time.Hour)
		r.awaitCalls(before + 1)
	}
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"), "ten hours of open lane is not a failed turn")
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	close(release)

	r.await(view.ID, "decided")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
	require.Equal(t, 1, count1(r.runs.turnsStarted(), 1))
}

func TestRoom_ATurnThatEndedWhileTheLaneWasPausedIsNotCountedAsFailedAndRunsAgainAfterTheLaneOpens(t *testing.T) {
	r := newRig(t)
	var first sync.Once
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			ended := false
			first.Do(func() {
				c.r.setPaused(true)
				ended = true
			})
			if ended {
				c.endWithoutTool()
				return
			}
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return r.state(view.ID).Waiting == room.WaitPaused }, 10*time.Second, time.Millisecond, "the room says it waits for the lane")
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))

	r.runs.setPaused(false)
	r.svc.LaneOpened()

	r.await(view.ID, "decided")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_ATurnWaitsForAdmissionAndSaysWhyUntilTheLaneOpens(t *testing.T) {
	for name, c := range map[string]struct {
		refusal error
		waiting string
	}{
		"paused":     {run.ErrLanePaused, room.WaitPaused},
		"claude":     {run.ErrRuntimeUnusable, room.WaitRuntime},
		"persona":    {run.ErrPersonaBusy, room.WaitPersona},
		"full lanes": {run.ErrRunBusy, room.WaitSlots},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.runs.setScript(goodTurn)
			r.runs.refuse = c.refusal
			view := r.open("Which helper do we share?")

			eventually.Until(t, func() bool { return r.state(view.ID).Waiting == c.waiting }, 10*time.Second, time.Millisecond, "the room says why it waits")
			require.Empty(t, r.runs.runs())
			r.runs.mu.Lock()
			r.runs.refuse = nil
			r.runs.mu.Unlock()
			r.svc.LaneOpened()

			r.await(view.ID, "decided")
			require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
		})
	}
}

func TestRoom_ARoomWithNoLimitOnWaitingDoesNotGiveUpWhileTheLaneStaysPaused(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	r.runs.refuse = run.ErrLanePaused
	view := r.open("Which helper do we share?")
	r.awaitCalls(1)

	for range 5 {
		before := r.clockCalls()
		r.clock.Advance(time.Hour)
		r.awaitCalls(before + 1)
	}

	require.Equal(t, "open", r.state(view.ID).State)
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
}

func TestRoom_AnEngineThatRestartsAfterTurnThreeContinuesAtTurnFourWithNoStatementTwice(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 4 {
			c.waitUntilStopped()
			return
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return slices.Contains(r.runs.turnsStarted(), 4) }, 10*time.Second, time.Millisecond, "turn 4 starts")
	require.Len(t, r.said(view.ID), 3)

	r.runs.setScript(goodTurn)
	r.restart()

	r.await(view.ID, "decided")
	turns := map[int]int{}
	for _, s := range r.said(view.ID) {
		turns[s.Turn]++
	}
	for turn := 1; turn <= 8; turn++ {
		require.Equal(t, 1, turns[turn], "turn %d is said once", turn)
	}
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"), "a turn cut by a restart is not a failure")
	require.Equal(t, 2, count1(r.runs.turnsStarted(), 4))
	eventually.Until(t, func() bool { return len(r.announced()) == 1 }, 10*time.Second, time.Millisecond, "the decision is announced once")
}

func TestOpen_RefusesWhatNoRoomCanBeMadeOf(t *testing.T) {
	r := newRig(t)
	open := func(topic string, ids ...string) error {
		_, err := r.svc.Open(t.Context(), room.OpenInput{PersonaIDs: ids, Topic: topic})
		return err
	}

	require.ErrorIs(t, open("Topic", partyA), domain.ErrInvalid)
	require.ErrorIs(t, open("Topic", partyA, partyA), domain.ErrInvalid)
	require.ErrorIs(t, open("Topic", partyA, hostID), domain.ErrInvalid, "the host moderates and cannot be a party")
	require.ErrorIs(t, open("Topic", partyA, "nobody"), domain.ErrNotFound)
	require.ErrorIs(t, open("", partyA, partyB), domain.ErrInvalid)
	require.ErrorIs(t, open(strings.Repeat("x", 201), partyA, partyB), domain.ErrInvalid)
	require.ErrorIs(t, open("Topic", partyA, "Bad Id"), domain.ErrInvalid)
	require.Empty(t, r.runs.runs())
}

func TestOpen_AnOwnerRoomMayNameTheReviewerAndAnythingButTheHost(t *testing.T) {
	r := newRig(t)

	view, err := r.svc.Open(t.Context(), room.OpenInput{PersonaIDs: []string{reviewer, partyB}, Topic: "Review style"})

	require.NoError(t, err)
	require.Equal(t, "owner", view.Kind)
	require.Equal(t, "open", view.State)
	require.Equal(t, "Laurie", view.Parties[0].Name)
	require.Equal(t, "erlich", view.Moderator.ID)
	require.Empty(t, view.Task)
}

func TestRooms_ListsNewestFirstWithTheSequenceItWasReadAt(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	first := r.open("First")
	second := r.open("Second")

	list, err := r.svc.Rooms(t.Context(), room.Filter{})

	require.NoError(t, err)
	require.Equal(t, []string{second.ID, first.ID}, []string{list.Rooms[0].ID, list.Rooms[1].ID})
	require.Positive(t, list.AsOf)
	byState, err := r.svc.Rooms(t.Context(), room.Filter{States: []domain.RoomState{domain.RoomStateClosed}})
	require.NoError(t, err)
	require.Empty(t, byState.Rooms)
}

func TestContext_ALiveTurnGetsItsOneToolAndAnOldTurnRunGetsNone(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	r.open("Which helper do we share?")
	r.awaitRuns(1)

	got, ok, err := r.svc.Context(t.Context(), r.runs.runs()[0].Req.RunID)

	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, run.TaskRun{Tools: []string{}}, got)
	_, ok, err = r.svc.Context(t.Context(), domain.RunID("11111111-1111-4111-8111-111111111111"))
	require.NoError(t, err)
	require.False(t, ok)
}

func TestSay_RefusesRefsBecauseAnOwnerRoomHasNoFilesAndAnythingOutsideATurn(t *testing.T) {
	r := newRig(t)
	var refusal, second error
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			_, refusal = c.r.svc.Say(context.Background(), c.Req.RunID, room.SayInput{Stance: "propose", Text: "Fine.", Refs: []string{"main.go:3"}})
			_, _ = c.say("propose", "Fine.")
			_, second = c.say("propose", "Again.")
			return
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.ErrorIs(t, refusal, domain.ErrInvalid)
	require.ErrorContains(t, refusal, "no files")
	require.ErrorIs(t, second, domain.ErrConflict, "the tool is single use")
	_, err := r.svc.Say(t.Context(), domain.RunID("11111111-1111-4111-8111-111111111111"), room.SayInput{Stance: "propose", Text: "x"})
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestModerate_ASummaryTakesTextAndAProposalTakesADecisionAndNeverBoth(t *testing.T) {
	r := newRig(t)
	var wrongField, strayDecision, noRationale error
	r.runs.setScript(func(c *call) {
		switch c.Turn {
		case 3:
			_, strayDecision = c.moderate(room.ModerateInput{Action: "summary", Text: "ok", Decision: "no"})
		case 6:
			_, wrongField = c.moderate(room.ModerateInput{Action: "propose", Text: "Use it."})
			_, noRationale = c.moderate(room.ModerateInput{Action: "propose", Decision: "Use it."})
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.ErrorIs(t, strayDecision, domain.ErrInvalid)
	require.ErrorIs(t, wrongField, domain.ErrInvalid)
	require.ErrorContains(t, wrongField, "decision")
	require.ErrorIs(t, noRationale, domain.ErrInvalid)
}

func TestDrain_StopsEveryLoopAndLeavesTheRoomOpenForTheNextEngine(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) { c.waitUntilStopped() })
	view := r.open("Which helper do we share?")
	r.awaitRuns(1)

	r.svc.Drain()

	require.Equal(t, "open", r.state(view.ID).State)
	require.True(t, r.runs.stopped(r.runs.runs()[0].Req.RunID))
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
	_, err := r.svc.Open(t.Context(), room.OpenInput{PersonaIDs: []string{partyA, partyB}, Topic: "After the drain"})
	require.NoError(t, err)
	require.Equal(t, 1, len(r.runs.runs()), "a drained service starts nothing")
}

func TestRoom_APostMadeWhileTheTurnWaitsForTheLaneReachesThatTurnsPacket(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	r.runs.refuse = run.ErrLanePaused
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return r.state(view.ID).Waiting == room.WaitPaused }, 10*time.Second, time.Millisecond, "the turn waits for the lane")

	_, err := r.svc.Post(t.Context(), view.ID, "Use the standard library only.")
	require.NoError(t, err)
	r.runs.mu.Lock()
	r.runs.refuse = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()
	r.awaitRuns(1)

	require.Contains(t, r.runs.runs()[0].Req.Prompt, "Use the standard library only.")
}

func TestRoom_AnAnswerTurnThatWaitsForItsPersonaStartsNoRunAfterTheOtherAnswerEndedTheRoom(t *testing.T) {
	r := newRig(t)
	objected := make(chan struct{})
	r.runs.setScript(func(c *call) {
		switch c.Turn {
		case 6:
			r.runs.mu.Lock()
			r.runs.busy[partyB] = "busy-elsewhere"
			r.runs.mu.Unlock()
			goodTurn(c)
		case 7:
			_, _ = c.say("object", "No.")
			close(objected)
		default:
			goodTurn(c)
		}
	})
	view := r.open("Which helper do we share?")
	<-objected
	r.await(view.ID, "escalated")
	require.Equal(t, 7, len(r.runs.runs()))

	r.runs.mu.Lock()
	delete(r.runs.busy, partyB)
	r.runs.mu.Unlock()
	r.svc.LaneOpened()
	time.Sleep(300 * time.Millisecond)

	require.Equal(t, 7, len(r.runs.runs()), "no run starts for turn 8 of an escalated room")
	require.Equal(t, []int{1, 2, 3, 4, 5, 6, 7}, sortedTurns(r))
}

func sortedTurns(r *rig) []int {
	turns := r.runs.turnsStarted()
	slices.Sort(turns)
	return turns
}

func TestRoom_ATurnThatWaitsForAdmissionStopsWaitingWhenTheOwnerClosesTheRoom(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	r.runs.refuse = run.ErrLanePaused
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return r.state(view.ID).Waiting == room.WaitPaused }, 10*time.Second, time.Millisecond, "the turn waits for the lane")

	_, err := r.svc.Close(t.Context(), view.ID)
	require.NoError(t, err)
	r.runs.mu.Lock()
	r.runs.refuse = nil
	r.runs.mu.Unlock()
	r.svc.LaneOpened()
	time.Sleep(200 * time.Millisecond)

	require.Empty(t, r.runs.runs())
}

func TestRoom_APacketTooLongForARunEscalatesAtOnceWithItsRealReasonAndNeverCountsAsSilence(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	r.runs.startErr = errors.Join(domain.ErrInvalid, errors.New("prompt is too long"))

	view := r.open("Which helper do we share?")
	escalated := r.await(view.ID, "escalated")

	require.Contains(t, escalated.Ending, "could not be started")
	require.Contains(t, escalated.Ending, "prompt is too long")
	require.NotContains(t, escalated.Ending, "did not speak")
	require.Zero(t, count(r.eventNames(view.ID), "room.turn_failed"))
	require.Empty(t, r.runs.runs())
}

func TestRoom_ARunThatCannotStartForAnyOtherReasonCountsAsAFailedTurnAndRunsOnceMore(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	r.runs.startErr = errors.New("the folder is gone")

	view := r.open("Which helper do we share?")
	escalated := r.await(view.ID, "escalated")

	require.Equal(t, "Dinesh did not speak in turn 1 twice.", escalated.Ending)
	require.Equal(t, 2, count(r.eventNames(view.ID), "room.turn_failed"))
	rid, err := domain.ParseRoomID(view.ID)
	require.NoError(t, err)
	entries, err := r.store.RoomHistory(t.Context(), rid, 0, 100)
	require.NoError(t, err)
	var reasons []string
	for _, e := range entries {
		if failed, ok := e.Event.(domain.RoomTurnFailed); ok {
			reasons = append(reasons, failed.Reason)
		}
	}
	require.Equal(t, []string{"the turn could not start: the folder is gone", "the turn could not start: the folder is gone"}, reasons)
}

func TestRoom_OneFailureBeforeARestartAndOneAfterEscalateTheRoom(t *testing.T) {
	r := newRig(t)
	var attempts int
	var mu sync.Mutex
	r.runs.setScript(func(c *call) {
		if c.Turn != 2 {
			goodTurn(c)
			return
		}
		mu.Lock()
		attempts++
		attempt := attempts
		mu.Unlock()
		switch attempt {
		case 1, 3:
			c.endWithoutTool()
		default:
			c.waitUntilStopped()
		}
	})
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return count1(r.runs.turnsStarted(), 2) == 2 }, 10*time.Second, time.Millisecond, "the second try of turn 2 starts")
	require.Equal(t, 1, count(r.eventNames(view.ID), "room.turn_failed"))

	r.restart()

	escalated := r.await(view.ID, "escalated")
	require.Equal(t, "Gilfoyle did not speak in turn 2 twice.", escalated.Ending)
	require.Equal(t, 2, count(r.eventNames(view.ID), "room.turn_failed"))
	require.Equal(t, 3, count1(r.runs.turnsStarted(), 2))
}

func TestRoom_ATurnThatWasCountedAsEndedCannotStillSpeak(t *testing.T) {
	r := newRig(t)
	r.runs.stopHold = make(chan struct{})
	r.runs.stopCalls = make(chan struct{}, 8)
	var late error
	var spoke sync.Once
	r.runs.setScript(func(c *call) {
		if c.Turn != 1 {
			goodTurn(c)
			return
		}
		ran := false
		spoke.Do(func() {
			ran = true
			c.endWithoutTool()
			<-c.r.stopCalls
			_, late = c.say("propose", "One more thing.")
			close(c.r.stopHold)
		})
		if !ran {
			goodTurn(c)
		}
	})
	view := r.open("Which helper do we share?")
	r.await(view.ID, "decided")

	require.ErrorIs(t, late, domain.ErrConflict)
	first := r.said(view.ID)[0]
	require.NotEqual(t, "One more thing.", first.Text, "the late words were not kept")
	require.Equal(t, 1, count(r.eventNames(view.ID), "room.turn_failed"))
}

func (r *rig) onFlakyStore() *flakyRepo {
	r.svc.Drain()
	flaky := &flakyRepo{Repository: r.store, failing: true}
	r.svc = r.build(flaky)
	return flaky
}

func TestRoom_AFailedTurnWhoseRecordCannotBeWrittenWaitsBeforeItIsPlayedAgain(t *testing.T) {
	r := newRig(t)
	flaky := r.onFlakyStore()
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			c.endWithoutTool()
			return
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return flaky.tries() >= 1 }, 10*time.Second, time.Millisecond, "the failure is tried")

	time.Sleep(300 * time.Millisecond)

	require.Equal(t, 1, flaky.tries(), "the loop does not replay the turn at once while the store refuses")
	require.Equal(t, []int{1}, r.runs.turnsStarted())
	flaky.setFailing(false)
	r.awaitCalls(1)
	r.clock.Advance(2 * time.Second)
	r.await(view.ID, "escalated")
	require.Equal(t, 3, count1(r.runs.turnsStarted(), 1))
}

func TestRoom_AnEscalationWhoseRecordCannotBeWrittenWaitsBeforeItIsTriedAgain(t *testing.T) {
	r := newRig(t)
	flaky := r.onFlakyStore()
	r.runs.setScript(goodTurn)
	r.runs.startErr = errors.Join(domain.ErrInvalid, errors.New("prompt is too long"))
	view := r.open("Which helper do we share?")
	eventually.Until(t, func() bool { return flaky.tries() >= 1 }, 10*time.Second, time.Millisecond, "the escalation is tried")

	time.Sleep(300 * time.Millisecond)

	require.Equal(t, 1, flaky.tries(), "the loop does not try again at once while the store refuses")
	flaky.setFailing(false)
	r.awaitCalls(1)
	r.clock.Advance(2 * time.Second)
	escalated := r.await(view.ID, "escalated")
	require.Contains(t, escalated.Ending, "prompt is too long")
}

func TestRoom_AWarRoomWhoseSpeakerWasSentHomeIsSentToTheOwnerOnceAndTheLoopEnds(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(func(c *call) {
		if c.Turn == 2 {
			r.crew.sendHome(partyB)
		}
		goodTurn(c)
	})
	view := r.open("Which helper do we share?")

	escalated := r.await(view.ID, "escalated")

	require.Contains(t, escalated.Ending, "Gilfoyle was sent home")
	names := r.eventNames(view.ID)
	require.Equal(t, 1, count(names, "room.escalated"))
	started := len(r.runs.turnsStarted())
	time.Sleep(100 * time.Millisecond)
	r.clock.Advance(10 * time.Second)
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, started, len(r.runs.turnsStarted()), "no turn starts after it, the loop ended")
	require.Equal(t, 1, count(r.eventNames(view.ID), "room.escalated"), "once, and no warning every two seconds")
}
