package e2e_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

const askArguments = `{"questions":[{"header":"Cache store","question":"Which store should the cache use?","options":[{"label":"SQLite","description":"One file next to the app."},{"label":"Postgres","description":"The database we already run."}],"recommended":["SQLite"]}],"why":"It decides where the cache lives.","blocking":%t}`

func askCall(blocking bool) string {
	return "fake:mcp owner_ask " + fmt.Sprintf(askArguments, blocking)
}

func picked(label string) domain.AskAnswer {
	return domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{label}}}}
}

func (w *taskWorld) openAskIn(t *testing.T, in domain.AskedIn) (asks.View, bool) {
	t.Helper()
	listing, err := w.b.Asks.List(t.Context())
	require.NoError(t, err)
	for _, group := range listing.Open {
		for _, view := range group {
			if view.Ask.Origin().In == in {
				return view, true
			}
		}
	}
	return asks.View{}, false
}

func (w *taskWorld) awaitOpenAskIn(t *testing.T, in domain.AskedIn) asks.View {
	t.Helper()
	var found asks.View
	eventually.Until(t, func() bool {
		var ok bool
		found, ok = w.openAskIn(t, in)
		return ok
	}, 2*time.Minute, 20*time.Millisecond, "a persona asks the owner from a %s", in)
	return found
}

func (w *taskWorld) awaitDelivered(t *testing.T, id domain.AskID) asks.View {
	t.Helper()
	var view asks.View
	eventually.Until(t, func() bool {
		var err error
		view, err = w.b.Asks.Get(t.Context(), id.String())
		require.NoError(t, err)
		return view.Ask.Delivered()
	}, 2*time.Minute, 20*time.Millisecond, "the answer to %s is delivered", id)
	return view
}

func (w *taskWorld) eventsNamed(t *testing.T, name string) int {
	t.Helper()
	entries, err := w.store.After(t.Context(), 0, 100000)
	require.NoError(t, err)
	n := 0
	for _, e := range entries {
		if e.Event.EventName() == name {
			n++
		}
	}
	return n
}

func messagesStarting(texts []string, prefix string) int {
	n := 0
	for _, text := range texts {
		if strings.HasPrefix(text, prefix) {
			n++
		}
	}
	return n
}

func TestAskWalk_APersonaAsksInItsConversationGoesOnWorkingAndReadsTheAnswerInTheSameTurn(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	sent, err := f.b.Thread.Send(t.Context(), "dinesh", "fake:askfree go")
	require.NoError(t, err)

	asked := f.awaitOpenAskIn(t, domain.AskedInConversation)
	id := asked.Ask.ID()
	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, sent.RunID)
		return hasText(texts, "Going on with the parts the answer does not change.")
	}, time.Minute, 20*time.Millisecond, "the persona goes on after asking")
	live, held, err := f.b.Run.LiveOf(t.Context(), "dinesh")
	require.NoError(t, err)
	require.True(t, held)
	require.True(t, live.TurnRunning, "the call returned at once and the turn goes on")
	require.False(t, asked.Ask.Blocking())
	require.Equal(t, sent.RunID, asked.Ask.Origin().Run.String())
	require.Equal(t, asks.GoesToRun, asked.GoesTo)

	_, err = f.b.Asks.Answer(t.Context(), id.String(), picked("Postgres"))
	require.NoError(t, err)

	delivered := f.awaitDelivered(t, id)
	require.Equal(t, domain.AskRouteRun, delivered.Ask.Delivery().Route)
	require.Equal(t, sent.RunID, delivered.Ask.Delivery().Run.String())
	eventually.Until(t, func() bool {
		texts, _ := f.runTexts(t, sent.RunID)
		return hasText(texts, "Read the answer in the same turn: Answer to question "+id.String())
	}, time.Minute, 20*time.Millisecond, "the persona reads the answer inside the turn that asked")
	texts, _ := f.runTexts(t, sent.RunID)
	require.Equal(t, 1, messagesStarting(texts, "Answer to question "+id.String()), "the answer is sent once")
}

func TestAskWalk_ABlockingQuestionHoldsTheTasksStoppedRunAndTheAnswerResumesItWithTheAnswer(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, askCall(true)))
	asked := f.awaitOpenAskIn(t, domain.AskedInTask)
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, "fake:crash"))

	eventually.Until(t, func() bool { return f.b.Schedule.Waiting(t.Context())[f.tasks["x"]] == schedule.WaitingForAnswer }, time.Minute, 50*time.Millisecond, "the task waits for the answer, the reason is %q", f.b.Schedule.Waiting(t.Context())[f.tasks["x"]])
	eventually.Never(t, func() bool { return f.runEvents(t, "x", "run.resumed") > 0 }, 2*time.Second, 100*time.Millisecond, "a stopped run is not resumed while its blocking question is open")
	require.True(t, asked.Ask.Blocking())
	require.Equal(t, f.tasks["x"], asked.Ask.Origin().Task)

	_, err := f.b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("Postgres"))
	require.NoError(t, err)

	eventually.Until(t, func() bool { return f.runEvents(t, "x", "run.resumed") == 1 }, time.Minute, 50*time.Millisecond, "the answer lets the scheduler resume the run")
	delivered := f.awaitDelivered(t, asked.Ask.ID())
	require.Equal(t, first.Run, delivered.Ask.Delivery().Run.String(), "the resumed run is the same run, and the answer goes into it")
	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
	require.Equal(t, 1, f.get(t, "x").Attempts, "waiting for an answer spent no attempt")
}

func TestAskWalk_AnAnswerToAQuestionFromAFinishedTaskReachesThePersonasConversation(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")
	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, askCall(false)))
	asked := f.awaitOpenAskIn(t, domain.AskedInTask)
	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")

	late, err := f.b.Asks.Get(t.Context(), asked.Ask.ID().String())
	require.NoError(t, err)
	require.Equal(t, asks.GoesToConversation, late.GoesTo)
	_, err = f.b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("SQLite"))
	require.NoError(t, err)

	delivered := f.awaitDelivered(t, asked.Ask.ID())
	require.Equal(t, domain.AskRouteConversation, delivered.Ask.Delivery().Route)
	chat := delivered.Ask.Delivery().Run.String()
	require.NotEqual(t, first.Run, chat)
	texts, _ := f.runTexts(t, chat)
	require.Equal(t, 1, messagesStarting(texts, "Answer to question "+asked.Ask.ID().String()))
	require.True(t, hasText(texts, "Task x"), "the late answer names the task it was asked in")
}

func TestAskWalk_AReviewerWhoAsksAndWaitsHoldsTheReviewWithoutAFailedGateAndReviewsAgainAfterTheAnswer(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[askreview] Add the alpha module")
	alpha := taskOf("alpha")

	asked := w.awaitOpenAskIn(t, domain.AskedInReview)
	require.Equal(t, alpha, asked.Ask.Origin().Task.String())
	require.True(t, asked.Ask.Blocking())
	eventually.Never(t, func() bool { return w.taskOnBoard(alpha).State != "verifying" }, 2*time.Second, 100*time.Millisecond, "the review waits for the answer")

	_, err := w.b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("SQLite"))
	require.NoError(t, err)

	w.a.awaitGoal(goalID, "ready_to_ship")
	delivered := w.awaitDelivered(t, asked.Ask.ID())
	require.NotEqual(t, asked.Ask.Origin().Run, delivered.Ask.Delivery().Run, "the answer went to the review that ran after it")
	require.Equal(t, 1, w.taskOnBoard(alpha).Attempts, "waiting spent no attempt")
	require.Zero(t, w.eventsNamed(t, "task.changes_requested"), "waiting was not a failed review")
}

func TestAskWalk_AWarRoomPartyWhoAsksAndWaitsHoldsTheTurnAndTheSameTurnRunsAgainAfterTheAnswer(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, _ := w.startGoal("[pingpong] [askroom] Add the alpha module")
	room := w.awaitRooms(goalID, 1)[0]

	asked := w.awaitOpenAskIn(t, domain.AskedInRoom)
	require.Equal(t, room.ID, asked.Ask.Origin().Room.String())
	var waiting struct {
		Waiting    string `json:"waiting"`
		Statements int    `json:"statements"`
	}
	eventually.Until(t, func() bool {
		w.a.get("/api/v1/snapshot/room/"+room.ID, &waiting)
		return waiting.Waiting == "answer"
	}, time.Minute, 20*time.Millisecond, "the room waits for the answer, it says %q", waiting.Waiting)
	require.Zero(t, waiting.Statements)
	require.Zero(t, w.eventsNamed(t, "room.turn_failed"))

	_, err := w.b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("Postgres"))
	require.NoError(t, err)

	decided := w.awaitRoom(goalID, 1, "decided")
	require.Equal(t, 8, decided.Statements)
	require.Len(t, w.toolsOfRoomTurns(), 9, "turn 1 ran a second time, the other seven once")
	require.Zero(t, w.eventsNamed(t, "room.turn_failed"), "a turn that waited for an answer did not fail")
	w.awaitDelivered(t, asked.Ask.ID())
}

func TestAskWalk_TheHostAsksWhilePlanningThePlanWaitsForTheAnswerAndTheNextPlanningRunGetsIt(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	submitted := w.submitBrief(t, "[askplan] Add the alpha module")

	asked := w.awaitOpenAskIn(t, domain.AskedInPlanning)
	require.Equal(t, submitted.ID, asked.Ask.Origin().Goal.String())
	eventually.Until(t, func() bool { return w.goalView(t, submitted.ID).PlanWait == goal.PlanWaitAnswer }, time.Minute, 20*time.Millisecond, "the plan waits for the answer")
	require.Equal(t, "planning", w.goalView(t, submitted.ID).State)

	_, err := w.b.Asks.Answer(t.Context(), asked.Ask.ID().String(), picked("SQLite"))
	require.NoError(t, err)

	w.a.awaitGoal(submitted.ID, "proposed")
	delivered := w.awaitDelivered(t, asked.Ask.ID())
	require.NotEqual(t, asked.Ask.Origin().Run, delivered.Ask.Delivery().Run, "the answer went to the planning run after it")
	require.Zero(t, w.eventsNamed(t, "goal.plan_failed"), "a planning run that asked and waited did not fail")
}
