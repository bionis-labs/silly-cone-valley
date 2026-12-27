package room_test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

func (r *rig) stuck(n, attempts int) (domain.Task, []domain.Receipt) {
	r.t.Helper()
	fix := newTaskFixture(r.t)
	task := fix.verifying(n, partyA, attempts, commitTwo)
	r.board.put(task)
	return task, []domain.Receipt{fix.changes(task, commitOne, "tests"), fix.changes(task, commitTwo, "tests")}
}

func (r *rig) settle(task domain.Task, receipts []domain.Receipt) error {
	return r.svc.ReviewSettled(r.t.Context(), task, receipts)
}

func (r *rig) roomsOf(id domain.TaskID) []domain.Room {
	r.t.Helper()
	found, err := r.store.Rooms(r.t.Context(), room.Filter{Task: id})
	require.NoError(r.t, err)
	return found.Rooms
}

func (r *rig) onlyRoomOf(id domain.TaskID) domain.Room {
	r.t.Helper()
	rooms := r.roomsOf(id)
	require.Len(r.t, rooms, 1)
	return rooms[0]
}

func (r *rig) holdTurns() { r.runs.setScript(func(c *call) { c.waitUntilStopped() }) }

func TestReviewSettled_TwoRequestsForChangesInTheSameCategoryOpenOneRoomBetweenTheBuilderAndTheReviewer(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	task, receipts := r.stuck(1, 2)

	require.NoError(t, r.settle(task, receipts))

	opened := r.onlyRoomOf(task.ID())
	require.Equal(t, [2]domain.PersonaID{partyA, reviewer}, opened.Parties())
	require.Equal(t, hostID, opened.Moderator().String())
	require.Equal(t, "Review ping-pong on Rate limit: tests", opened.Topic().String())
	require.Equal(t, domain.RoomTrigger{Kind: domain.RoomTriggerReviewPingPong, TaskID: task.ID(), GoalID: task.GoalID(), ProjectID: task.ProjectID(), Attempt: 2}, opened.Trigger())
	require.True(t, opened.Conversed())
	for _, want := range []string{"Title: Rate limit", "Objective: 429 over the limit", "a1. one", "Scope: internal/**", "tests", "api.go:7", "the tests is missing", "Fix: add it", "I read the diff", commitOne[:8], commitTwo[:8]} {
		require.Contains(t, opened.Facts().String(), want)
	}
	decided := r.await(opened.ID().String(), "decided")
	require.Equal(t, "engine", decided.Decision.By)
	require.Equal(t, 1, count(r.eventNames(opened.ID().String()), "room.opened"))
}

func TestReviewSettled_WithTwoReviewersTheOneWhoWroteTheNewestReviewArguesAndTheFirstStandsInWhenTheyLeft(t *testing.T) {
	cases := map[string]struct{ wrote, argues domain.PersonaID }{
		"the second reviewer wrote it": {"danny", "danny"},
		"the first reviewer wrote it":  {reviewer, reviewer},
		"the writer is off the floor":  {"russ", reviewer},
	}
	for name, tt := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.holdTurns()
			r.crew.add(persona("danny", "Danny", domain.RoleReviewer))
			fix := newTaskFixture(t)
			task := fix.verifying(1, partyA, 2, commitTwo)
			r.board.put(task)

			require.NoError(t, r.settle(task, []domain.Receipt{fix.changesBy(reviewer, task, commitOne, "tests"), fix.changesBy(tt.wrote, task, commitTwo, "tests")}))

			require.Equal(t, [2]domain.PersonaID{partyA, tt.argues}, r.onlyRoomOf(task.ID()).Parties())
		})
	}
}

func TestReviewSettled_TheSameFiringTwiceWritesOneRoomAndStartsOneLoop(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, receipts := r.stuck(1, 2)

	require.NoError(t, r.settle(task, receipts))
	require.NoError(t, r.settle(task, receipts))

	opened := r.onlyRoomOf(task.ID())
	r.awaitRuns(1)
	require.Equal(t, 1, count(r.eventNames(opened.ID().String()), "room.opened"))
	require.Len(t, r.runs.runs(), 1, "one loop, one first turn")
}

func TestReviewSettled_ARoomThatAlreadyExistsIsAnswersEvenWhenTheGuardWouldNowRefuseIt(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	for n := 1; n <= room.MaxConversingRoomsPerGoal; n++ {
		task, receipts := r.stuck(n, 2)
		require.NoError(t, r.settle(task, receipts))
	}
	again, receipts := r.stuck(3, 2)

	require.NoError(t, r.settle(again, receipts))

	require.Len(t, r.roomsOf(again.ID()), 1, "the replay after a crash finds its room and does not open a fourth")
	require.True(t, r.onlyRoomOf(again.ID()).Conversed())
}

func TestReviewSettled_OpensNothingWhenTheRuleDoesNotFire(t *testing.T) {
	fix := newTaskFixture(t)
	cases := map[string]func(task domain.Task) []domain.Receipt{
		"one review": func(task domain.Task) []domain.Receipt {
			return []domain.Receipt{fix.changes(task, commitTwo, "tests")}
		},
		"findings in other categories": func(task domain.Task) []domain.Receipt {
			return []domain.Receipt{fix.changes(task, commitOne, "correctness"), fix.changes(task, commitTwo, "tests")}
		},
		"an approval is the newer review": func(task domain.Task) []domain.Receipt {
			return []domain.Receipt{fix.changes(task, commitOne, "tests"), fix.approval(task, commitTwo)}
		},
		"the same commit twice": func(task domain.Task) []domain.Receipt {
			return []domain.Receipt{fix.changes(task, commitTwo, "tests"), fix.changes(task, commitTwo, "tests")}
		},
		"the newest review is of an older commit than the one being settled": func(task domain.Task) []domain.Receipt {
			return []domain.Receipt{fix.changes(task, commitOne, "tests"), fix.changes(task, "4444444444444444444444444444444444444444", "tests")}
		},
		"no receipts": func(domain.Task) []domain.Receipt { return nil },
	}
	for name, receiptsOf := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			task, _ := r.stuck(1, 2)

			require.NoError(t, r.settle(task, receiptsOf(task)))

			require.Empty(t, r.roomsOf(task.ID()))
		})
	}
}

func TestReviewSettled_ATaskOutsideAGoalOpensNoRoom(t *testing.T) {
	r := newRig(t)
	fix := newTaskFixture(t)
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	contract, err := domain.ParseContract(domain.ContractInput{Title: "Rate limit", Objective: "429", Criteria: []string{"one"}})
	require.NoError(t, err)
	standalone, _ := domain.CreateTask(taskUID(9), project, contract, start)

	require.NoError(t, r.settle(standalone, []domain.Receipt{fix.changes(standalone, commitOne, "tests"), fix.changes(standalone, commitTwo, "tests")}))

	require.Empty(t, r.roomsOf(standalone.ID()))
}

func TestReviewSettled_ARepeatOnTheSameTaskOpensEscalatedWithNoRun(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	first, receipts := r.stuck(1, 2)
	require.NoError(t, r.settle(first, receipts))
	r.awaitRuns(1)

	later := newTaskFixture(t).verifying(1, partyA, 3, commitTwo)
	require.NoError(t, r.settle(later, receipts))

	rooms := r.roomsOf(first.ID())
	require.Len(t, rooms, 2)
	escalated := rooms[1]
	require.Equal(t, domain.RoomStateEscalated, escalated.State())
	require.False(t, escalated.Conversed())
	require.Contains(t, escalated.Ending(), "already met")
	require.Len(t, r.runs.runs(), 1, "the escalated room costs no run")
	require.Equal(t, []string{"room.opened"}, r.eventNames(escalated.ID().String()))
}

func TestReviewSettled_ATaskWithNoAttemptLeftOpensEscalatedWithTheReasonInWords(t *testing.T) {
	r := newRig(t)
	task, receipts := r.stuck(1, 3)

	require.NoError(t, r.settle(task, receipts))

	opened := r.onlyRoomOf(task.ID())
	require.Equal(t, domain.RoomStateEscalated, opened.State())
	require.False(t, opened.Conversed())
	require.Equal(t, "The task has used its 3 attempts, so an agreement could not start it again. It is yours to decide.", opened.Ending())
	require.Empty(t, r.runs.runs())
}

func TestReviewSettled_AMergeConflictIsNotAnAttemptSoTheRoomStillTalks(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, receipts := r.stuck(1, 3)
	r.board.history = map[domain.TaskID][]feed.Entry{task.ID(): {{Seq: 1, Event: domain.TaskMergeFailed{TaskScope: domain.TaskScope{TaskID: task.ID()}, Conflicts: []string{"a.go"}}}}}

	require.NoError(t, r.settle(task, receipts))

	require.True(t, r.onlyRoomOf(task.ID()).Conversed())
}

func TestReviewSettled_TheFourthRoomOfAGoalOpensEscalatedAndOwnerRoomsAreNotCounted(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	r.open("An owner room does not count against the goal")
	for n := 1; n <= room.MaxConversingRoomsPerGoal; n++ {
		task, receipts := r.stuck(n, 2)
		require.NoError(t, r.settle(task, receipts))
		require.True(t, r.onlyRoomOf(task.ID()).Conversed(), "room %d converses", n)
	}
	fourth, receipts := r.stuck(4, 2)

	require.NoError(t, r.settle(fourth, receipts))

	opened := r.onlyRoomOf(fourth.ID())
	require.Equal(t, domain.RoomStateEscalated, opened.State())
	require.Equal(t, "This goal already had 3 war rooms. It is yours to decide.", opened.Ending())
}

func TestReviewSettled_TwoTriggersAtTheThirdPlaceOfAGoalOpenOneConversingRoomAndOneEscalated(t *testing.T) {
	for attempt := range 5 {
		r := newRig(t)
		r.holdTurns()
		for n := 1; n <= room.MaxConversingRoomsPerGoal-1; n++ {
			task, receipts := r.stuck(n, 2)
			require.NoError(t, r.settle(task, receipts))
		}
		a, receiptsA := r.stuck(10, 2)
		b, receiptsB := r.stuck(11, 2)

		var racing sync.WaitGroup
		racing.Go(func() { require.NoError(t, r.settle(a, receiptsA)) })
		racing.Go(func() { require.NoError(t, r.settle(b, receiptsB)) })
		racing.Wait()

		conversing, err := r.store.Rooms(t.Context(), room.Filter{Goal: a.GoalID(), Conversed: true})
		require.NoError(t, err)
		require.Len(t, conversing.Rooms, room.MaxConversingRoomsPerGoal, "round %d", attempt)
		states := []domain.RoomState{r.onlyRoomOf(a.ID()).State(), r.onlyRoomOf(b.ID()).State()}
		require.ElementsMatch(t, []domain.RoomState{domain.RoomStateOpen, domain.RoomStateEscalated}, states, "round %d", attempt)
	}
}

func TestReviewSettled_TheFactsStayWithinTheirBudgetWhateverTheReviewsSay(t *testing.T) {
	for name, filler := range map[string]string{"quote marks": `"`, "tag characters": "\U000e0041", "plain letters": "abcdefghi", "line breaks": "a\n"} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.holdTurns()
			fix := newTaskFixture(t)
			task := fix.verifying(1, partyA, 2, commitTwo)
			r.board.put(task)
			var inputs []domain.FindingInput
			for range 12 {
				inputs = append(inputs, domain.FindingInput{Severity: "major", Category: "tests", Path: "api.go", Line: 7, Text: strings.Repeat(filler, 900/len(filler)), Fix: strings.Repeat(filler, 900/len(filler))})
			}
			review := func(commit string) domain.Receipt {
				verdict, err := domain.ParseVerdict(domain.VerdictInput{Verdict: "changes_requested", Reasoning: strings.Repeat(filler, 2900/len(filler)), Findings: inputs}, []string{"correctness", "tests"})
				require.NoError(t, err)
				return fix.receipt(task, commit, verdict)
			}

			require.NoError(t, r.settle(task, []domain.Receipt{review(commitOne), review(commitTwo)}))

			opened := r.onlyRoomOf(task.ID())
			require.True(t, opened.Conversed())
			require.LessOrEqual(t, len([]rune(strconv.Quote(opened.Facts().String()))), 2800)
			require.Contains(t, opened.Facts().String(), "Title: Rate limit", "the contract comes before the findings and is never cut")
		})
	}
}

func TestReviewSettled_NoHostOrNoReviewerMeansNoRoomAndNoError(t *testing.T) {
	r := newRig(t)
	fix := newTaskFixture(t)
	task := fix.verifying(1, "someone-who-left", 2, commitTwo)
	r.board.put(task)

	require.NoError(t, r.settle(task, []domain.Receipt{fix.changes(task, commitOne, "tests"), fix.changes(task, commitTwo, "tests")}))

	require.Empty(t, r.roomsOf(task.ID()))
}

func TestReviewSettled_AnEngineThatCannotWriteTheRoomSaysSoAndOpensNothing(t *testing.T) {
	r := newRig(t)
	flaky := &failingOpens{Repository: r.store}
	r.svc = room.New(flaky, r.crew, r.runs, r.env).WithTasks(r.board).WithMaxAttempts(3)
	task, receipts := r.stuck(1, 2)

	require.Error(t, r.settle(task, receipts))
	require.Empty(t, r.roomsOf(task.ID()))
}

type failingOpens struct{ room.Repository }

func (f *failingOpens) OpenRoom(context.Context, domain.Room, ...domain.Event) (domain.Room, bool, error) {
	return domain.Room{}, false, context.DeadlineExceeded
}

func (r *rig) follow() {
	r.t.Helper()
	require.NoError(r.t, r.svc.Recover(r.t.Context()))
}

func (r *rig) openStuckRoom(n int) (domain.Task, domain.Room) {
	r.t.Helper()
	task, receipts := r.stuck(n, 2)
	require.NoError(r.t, r.settle(task, receipts))
	return task, r.onlyRoomOf(task.ID())
}

func (r *rig) awaitClosed(id domain.RoomID, reason string) domain.Room {
	r.t.Helper()
	var got domain.Room
	eventually.Until(r.t, func() bool {
		var err error
		got, err = r.store.GetRoom(r.t.Context(), id)
		return err == nil && got.State() == domain.RoomStateClosed
	}, 30*time.Second, 5*time.Millisecond, "the room is closed")
	require.Equal(r.t, reason, got.Ending())
	require.Equal(r.t, domain.RoomByEngine, got.ClosedBy())
	return got
}

func TestReconcile_ARoomWhoseTaskEndedIsClosedByTheEngineAndItsLiveTurnIsStopped(t *testing.T) {
	cases := map[string]struct {
		event  func(task domain.Task) (domain.Task, domain.Event)
		reason string
	}{
		"the task was cancelled":       {func(task domain.Task) (domain.Task, domain.Event) { return cancelled(t, task) }, "the task was cancelled"},
		"you started the task by hand": {func(domain.Task) (domain.Task, domain.Event) { return restarted(t, 1) }, "you started the task by hand"},
		"the task was frozen": {func(task domain.Task) (domain.Task, domain.Event) {
			frozen := task
			frozen, events, err := frozen.Freeze("a breaker", start)
			require.NoError(t, err)
			return frozen, events[0]
		}, "the task was frozen"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.holdTurns()
			task, opened := r.openStuckRoom(1)
			r.awaitRuns(1)
			r.follow()

			changed, event := c.event(task)
			r.board.put(changed)
			r.log.add(event)

			r.awaitClosed(opened.ID(), c.reason)
			eventually.Until(t, func() bool { return r.runs.stopped(r.runs.runs()[0].Req.RunID) }, 10*time.Second, time.Millisecond, "the live turn's run is stopped")
		})
	}
}

func cancelled(t *testing.T, task domain.Task) (domain.Task, domain.Event) {
	t.Helper()
	next, events, err := task.Cancel(start)
	require.NoError(t, err)
	return next, events[0]
}

func restarted(t *testing.T, n int) (domain.Task, domain.Event) {
	t.Helper()
	task := newTaskFixture(t).active(n, partyA, 3)
	return task, domain.TaskStarted{TaskScope: domain.TaskScope{TaskID: task.ID()}, RunID: "run-3", PersonaID: partyA, Attempt: 3, At: start}
}

func TestReconcile_ADeferredTaskClosesItsRoom(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, opened := r.openStuckRoom(1)
	r.follow()
	deferred, _, err := newTaskFixture(t).readyAfter(1, partyA, 2).Defer(start)
	require.NoError(t, err)
	r.board.put(deferred)
	r.log.add(domain.TaskDeferred{TaskScope: domain.TaskScope{TaskID: task.ID()}, At: start})

	r.awaitClosed(opened.ID(), "you deferred the task")
}

func TestReconcile_ACancelledGoalClosesTheRoomsOfEveryTaskEvenWhenNoTaskEventCame(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	_, opened := r.openStuckRoom(1)
	r.follow()
	goalID, err := domain.ParseGoalID(goalUID)
	require.NoError(t, err)
	project, err := domain.ParseProjectID(projectUID)
	require.NoError(t, err)
	base, err := domain.ParseGitHash(commitOne)
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Ship the limiter")
	require.NoError(t, err)
	goal, _ := domain.SubmitGoal(goalID, project, brief, []domain.RootCommit{{Root: "repo", Commit: base}}, start)
	goal, _, err = goal.Cancel(start)
	require.NoError(t, err)
	r.board.putGoal(goal)

	r.log.add(domain.GoalCancelled{GoalScope: domain.GoalScope{GoalID: goalID}, At: start})

	r.awaitClosed(opened.ID(), "the goal was cancelled")
}

func TestReconcile_AnEscalatedRoomIsClosedWhenItsTaskIsCancelled(t *testing.T) {
	r := newRig(t)
	task, receipts := r.stuck(1, 3)
	require.NoError(t, r.settle(task, receipts))
	opened := r.onlyRoomOf(task.ID())
	require.Equal(t, domain.RoomStateEscalated, opened.State())
	r.follow()

	gone, event := cancelled(t, task)
	r.board.put(gone)
	r.log.add(event)

	r.awaitClosed(opened.ID(), "the task was cancelled")
}

func TestReconcile_ADecidedRoomAndAnOwnerRoomAreLeftAlone(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	task, opened := r.openStuckRoom(1)
	r.await(opened.ID().String(), "decided")
	r.holdTurns()
	owner := r.open("A question for two personas")
	r.follow()

	started, event := restarted(t, 1)
	r.board.put(started)
	r.log.add(event)
	cancelledTask, cancelEvent := cancelled(t, task)
	r.board.put(cancelledTask)
	r.log.add(cancelEvent)
	r.log.add(domain.TaskDeferred{TaskScope: domain.TaskScope{TaskID: task.ID()}, At: start})

	time.Sleep(100 * time.Millisecond)
	got, err := r.store.GetRoom(t.Context(), opened.ID())
	require.NoError(t, err)
	require.Equal(t, domain.RoomStateDecided, got.State(), "the engine's own restart of a decided task never closes its room")
	require.Equal(t, "open", r.state(owner.ID).State)
}

func TestReconcile_AtStartARoomWhoseTaskEndedWhileTheEngineWasDownIsClosedBeforeItsLoopRuns(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, opened := r.openStuckRoom(1)
	r.awaitRuns(1)
	gone, _ := cancelled(t, task)
	r.board.put(gone)

	r.restart()

	r.awaitClosed(opened.ID(), "the task was cancelled")
}

func TestFollow_EveryRoomEventTellsTheSchedulerSomethingChanged(t *testing.T) {
	r := newRig(t)
	var changed sync.Mutex
	calls := 0
	r.svc = r.svc.AfterChange(func() {
		changed.Lock()
		defer changed.Unlock()
		calls++
	})
	r.follow()

	r.log.add(domain.RoomDecided{RoomScope: domain.RoomScope{RoomID: fixtureRoom}, Decision: "x", By: domain.RoomByOwner, At: start})

	eventually.Until(t, func() bool {
		changed.Lock()
		defer changed.Unlock()
		return calls > 0
	}, 10*time.Second, time.Millisecond, "the scheduler is told")
}

func (c *call) sayRefs(stance, text string, refs ...string) (room.Ack, error) {
	return c.r.svc.Say(context.Background(), c.Req.RunID, room.SayInput{Stance: stance, Text: text, Refs: refs})
}

func TestTurns_OnlyTheArguingTurnsOfATaskRoomReadItsFilesInALookWorktreeThatIsRemoved(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	_, opened := r.openStuckRoom(1)
	r.await(opened.ID().String(), "decided")

	dirs := map[int]string{}
	for _, tr := range r.runs.runs() {
		dirs[turnOf(tr.Req.Folder)] = tr.Req.Dir
	}
	name := func(turn int) string {
		return repositoryPath + "/.scv/worktrees/" + room.FolderPrefix + opened.ID().String() + "-" + strconv.Itoa(turn)
	}
	require.Equal(t, map[int]string{1: name(1), 2: name(2), 3: "", 4: name(4), 5: name(5), 6: "", 7: "", 8: ""}, dirs)
	require.ElementsMatch(t, []string{
		repositoryPath + "@" + commitTwo + "=" + room.FolderPrefix + opened.ID().String() + "-1",
		repositoryPath + "@" + commitTwo + "=" + room.FolderPrefix + opened.ID().String() + "-2",
		repositoryPath + "@" + commitTwo + "=" + room.FolderPrefix + opened.ID().String() + "-4",
		repositoryPath + "@" + commitTwo + "=" + room.FolderPrefix + opened.ID().String() + "-5",
	}, r.files.looked())
	eventually.Until(t, func() bool { return len(r.files.removed()) == 4 }, 10*time.Second, time.Millisecond, "every look worktree is removed")
	for _, tr := range r.runs.runs() {
		files := turnOf(tr.Req.Folder) != 3 && turnOf(tr.Req.Folder) != 6 && turnOf(tr.Req.Folder) < 7
		require.Equal(t, files, strings.Contains(tr.Req.Prompt, "path:line"), "turn %d", turnOf(tr.Req.Folder))
	}
}

func TestTurns_ARefIsCheckedAgainstTheTasksCommitAndARefusedOneIsTriedAgainInTheSameRun(t *testing.T) {
	r := newRig(t)
	refusals := map[string]error{}
	r.runs.setScript(func(c *call) {
		if c.Turn == 1 {
			for _, ref := range []string{"api.go:11", "missing.go:1", "../outside.go:1", "api.go", "api.go:0", "api.go:abc"} {
				_, refusals[ref] = c.sayRefs("propose", "The helper is wrong.", ref)
			}
			_, refusals["api.go:7"] = c.sayRefs("propose", "The helper is wrong at the cited line.", "api.go:7", "api.go:10")
			return
		}
		goodTurn(c)
	})
	_, opened := r.openStuckRoom(1)

	r.await(opened.ID().String(), "decided")

	for _, bad := range []string{"api.go:11", "missing.go:1", "../outside.go:1", "api.go", "api.go:0", "api.go:abc"} {
		require.ErrorIs(t, refusals[bad], domain.ErrInvalid, bad)
	}
	require.ErrorContains(t, refusals["api.go:11"], "has 10 lines")
	require.NoError(t, refusals["api.go:7"])
	require.Equal(t, []string{"api.go:7", "api.go:10"}, r.said(opened.ID().String())[0].Refs)
}

func TestTurns_ADecidingTurnAndAModeratorTurnCiteNothingEvenInATaskRoom(t *testing.T) {
	r := newRig(t)
	var refused error
	r.runs.setScript(func(c *call) {
		if c.Turn == 7 {
			_, refused = c.sayRefs("agree", "I follow it.", "api.go:7")
		}
		goodTurn(c)
	})
	_, opened := r.openStuckRoom(1)

	r.await(opened.ID().String(), "decided")

	require.ErrorIs(t, refused, domain.ErrInvalid)
}

func TestTurns_ALookThatCannotBeMadeLeavesTheTurnWithNoFilesAndTheRoomGoesOn(t *testing.T) {
	r := newRig(t)
	r.files.failChecks = context.DeadlineExceeded
	r.runs.setScript(goodTurn)
	_, opened := r.openStuckRoom(1)

	r.await(opened.ID().String(), "decided")

	for _, tr := range r.runs.runs() {
		require.Empty(t, tr.Req.Dir)
		require.NotContains(t, tr.Req.Prompt, "path:line")
	}
}

func TestDecisions_AreEveryDecidedRoomOfTheTaskNewestFirstAndNameWhoWasInTheRoom(t *testing.T) {
	r := newRig(t)
	r.runs.setScript(goodTurn)
	task, first := r.openStuckRoom(1)
	r.await(first.ID().String(), "decided")
	r.clock.Advance(time.Hour)
	later := newTaskFixture(t).verifying(1, partyA, 3, commitTwo)
	require.NoError(t, r.settle(later, []domain.Receipt{newTaskFixture(t).changes(later, commitOne, "tests"), newTaskFixture(t).changes(later, commitTwo, "tests")}))
	repeat := r.roomsOf(task.ID())[1]
	_, err := r.svc.Decide(t.Context(), repeat.ID().String(), "Skip the test and ship it.")
	require.NoError(t, err)

	got, err := r.svc.TaskDecisions(t.Context(), task.ID())

	require.NoError(t, err)
	require.Equal(t, []room.TaskDecision{
		{With: "the reviewer", Text: "Skip the test and ship it."},
		{With: "the reviewer", Text: "Use the shared helper.", Rationale: "Turn 1 and turn 2 both accept the helper."},
	}, got)
	none, err := r.svc.TaskDecisions(t.Context(), taskUID(99))
	require.NoError(t, err)
	require.Empty(t, none)
}

func TestReviewSettled_ATaskAlreadyCancelledGetsNoRoomAndUsesNoPlaceOfTheGoal(t *testing.T) {
	r := newRig(t)
	task, receipts := r.stuck(1, 2)
	gone, _ := cancelled(t, task)
	r.board.put(gone)

	require.NoError(t, r.settle(task, receipts))

	require.Empty(t, r.roomsOf(task.ID()))
	conversing, err := r.store.Rooms(t.Context(), room.Filter{Goal: task.GoalID(), Conversed: true})
	require.NoError(t, err)
	require.Empty(t, conversing.Rooms)
}

func TestReviewSettled_ATaskCancelledBetweenTheCheckAndTheWriteGetsARoomThatIsClosedAtOnceAndRunsNothing(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, receipts := r.stuck(1, 2)
	gone, _ := cancelled(t, task)
	r.board.changeAfterNextRead(gone)

	require.NoError(t, r.settle(task, receipts))

	opened := r.onlyRoomOf(task.ID())
	r.awaitClosed(opened.ID(), "the task was cancelled")
	require.Empty(t, r.runs.runs(), "no turn ran for a dead task")
}

func TestFollow_ACancelThatCouldNotBeCheckedIsCheckedAgainAfterAWaitAndClosesTheRoom(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, opened := r.openStuckRoom(1)
	r.follow()
	gone, event := cancelled(t, task)
	r.board.put(gone)
	r.board.failing.Store(true)
	r.log.add(event)
	time.Sleep(50 * time.Millisecond)
	current, err := r.store.GetRoom(t.Context(), opened.ID())
	require.NoError(t, err)
	require.Equal(t, domain.RoomStateOpen, current.State(), "the store was down, so nothing could be decided yet")
	r.board.failing.Store(false)

	eventually.Until(t, func() bool {
		r.clock.Advance(10 * time.Second)
		got, err := r.store.GetRoom(t.Context(), opened.ID())
		return err == nil && got.State() == domain.RoomStateClosed
	}, 30*time.Second, 5*time.Millisecond, "the follower waits and checks every room again")
}

type failsTheFirstListing struct {
	room.Repository
	mu     sync.Mutex
	failed bool
}

func (f *failsTheFirstListing) Rooms(ctx context.Context, filter room.Filter) (room.Snapshot, error) {
	f.mu.Lock()
	first := !f.failed
	f.failed = true
	f.mu.Unlock()
	if first {
		return room.Snapshot{}, context.DeadlineExceeded
	}
	return f.Repository.Rooms(ctx, filter)
}

func TestRecover_WhenTheFirstListingFailsTheFollowerWaitsReconcilesAndThenStillClosesRoomsOnTheirEvents(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, opened := r.openStuckRoom(1)
	r.awaitRuns(1)
	r.svc.Drain()
	r.svc = r.build(&failsTheFirstListing{Repository: r.store})

	require.Error(t, r.svc.Recover(t.Context()), "the failure is reported")
	require.Zero(t, r.log.streams.Load(), "the follower waits before it follows")
	eventually.Until(t, func() bool {
		r.clock.Advance(10 * time.Second)
		return r.log.streams.Load() > 0
	}, 30*time.Second, 5*time.Millisecond, "after its wait the follower reconciles and follows")
	gone, event := cancelled(t, task)
	r.board.put(gone)
	r.log.add(event)

	r.awaitClosed(opened.ID(), "the task was cancelled")
}

func TestFollow_AnEventThatCouldNotBeHandledIsNotSkippedWhenTheFullCheckFailsToo(t *testing.T) {
	r := newRig(t)
	r.holdTurns()
	task, opened := r.openStuckRoom(1)
	r.follow()
	gone, event := cancelled(t, task)
	r.board.put(gone)
	r.board.failing.Store(true)
	r.log.add(event)
	eventually.Until(t, func() bool { return r.log.streams.Load() >= 1 }, 10*time.Second, time.Millisecond, "the follower is running")
	for range 3 {
		r.clock.Advance(10 * time.Second)
		time.Sleep(20 * time.Millisecond)
	}
	current, err := r.store.GetRoom(t.Context(), opened.ID())
	require.NoError(t, err)
	require.Equal(t, domain.RoomStateOpen, current.State(), "the store is still down")
	r.board.failing.Store(false)

	eventually.Until(t, func() bool {
		r.clock.Advance(10 * time.Second)
		got, err := r.store.GetRoom(t.Context(), opened.ID())
		return err == nil && got.State() == domain.RoomStateClosed
	}, 30*time.Second, 5*time.Millisecond, "the event is handled once the store is back")
}
