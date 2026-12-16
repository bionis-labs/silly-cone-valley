package e2e_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
)

type taskRoomWorld struct {
	*researchWorld
	roomArgs string
}

func newTaskRoomWorld(t *testing.T) *taskRoomWorld {
	t.Helper()
	dir := t.TempDir()
	args := filepath.Join(dir, "room-args.jsonl")
	rw := newScenarioWorld(t, "warroom", nil, nil, "SCV_FAKE_ROOM_ARGS_FILE="+args, "SCV_FAKE_ONCE_FILE="+filepath.Join(dir, "once"))
	return &taskRoomWorld{researchWorld: rw, roomArgs: args}
}

type goalRoom struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	Kind      string `json:"kind"`
	TaskID    string `json:"task_id"`
	Attempt   int    `json:"attempt"`
	Topic     string `json:"topic"`
	Conversed bool   `json:"conversed"`
	Ending    string `json:"ending"`
	ClosedBy  string `json:"closed_by"`
	Parties   []struct {
		ID string `json:"id"`
	} `json:"parties"`
	TurnRunID  string `json:"turn_run_id"`
	Statements int    `json:"statements"`
}

func (w *taskRoomWorld) goalRooms(goalID string) []goalRoom {
	w.t().Helper()
	var listing struct {
		Rooms []goalRoom `json:"rooms"`
	}
	w.a.get("/api/v1/snapshot/rooms?goal="+goalID, &listing)
	slices.Reverse(listing.Rooms)
	return listing.Rooms
}

func (w *taskRoomWorld) t() *testing.T { return w.a.t }

func (w *taskRoomWorld) awaitRooms(goalID string, n int) []goalRoom {
	w.t().Helper()
	var rooms []goalRoom
	eventually.Until(w.t(), func() bool {
		rooms = w.goalRooms(goalID)
		return len(rooms) >= n
	}, 2*time.Minute, 10*time.Millisecond, "the goal has %d war rooms", n)
	return rooms
}

func (w *taskRoomWorld) awaitRoom(goalID string, n int, state string) goalRoom {
	w.t().Helper()
	var room goalRoom
	eventually.Until(w.t(), func() bool {
		rooms := w.goalRooms(goalID)
		if len(rooms) < n {
			return false
		}
		room = rooms[n-1]
		return room.State == state
	}, 2*time.Minute, 10*time.Millisecond, "war room %d reaches %s", n, state)
	return room
}

type boardWaiting struct {
	ID              string `json:"id"`
	State           string `json:"state"`
	Attempts        int    `json:"attempts"`
	Waiting         string `json:"waiting"`
	WaitingNeedsYou bool   `json:"waiting_needs_you"`
	Persona         string `json:"persona_id"`
}

func (w *taskRoomWorld) taskOnBoard(id string) boardWaiting {
	w.t().Helper()
	var board struct {
		Tasks []boardWaiting `json:"tasks"`
	}
	w.a.get("/api/v1/snapshot/board", &board)
	for _, tk := range board.Tasks {
		if tk.ID == id {
			return tk
		}
	}
	require.FailNow(w.t(), "the task is not on the board", id)
	return boardWaiting{}
}

func (w *taskRoomWorld) startedBy(taskID string) []string {
	w.t().Helper()
	history, err := w.store.TaskHistory(w.t().Context(), domain.TaskID(taskID), 0, 1000)
	require.NoError(w.t(), err)
	var personas []string
	for _, entry := range history {
		if started, ok := entry.Event.(domain.TaskStarted); ok {
			personas = append(personas, started.PersonaID.String())
		}
	}
	return personas
}

func (w *taskRoomWorld) toolsOfRoomTurns() []string {
	w.t().Helper()
	file, err := os.Open(w.roomArgs)
	require.NoError(w.t(), err)
	defer file.Close()
	var tools []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var args []string
		require.NoError(w.t(), json.Unmarshal(scanner.Bytes(), &args))
		at := slices.Index(args, "--tools")
		if at < 0 {
			tools = append(tools, "regular")
			continue
		}
		tools = append(tools, args[at+1])
	}
	require.NoError(w.t(), scanner.Err())
	slices.Sort(tools)
	return tools
}

func (w *taskRoomWorld) startGoal(brief string) (goalID string, taskIDOf func(key string) string) {
	w.t().Helper()
	goal := w.submitBrief(w.t(), brief)
	w.a.awaitGoal(goal.ID, "proposed")
	w.a.ok("goal.approve", fmt.Sprintf(`{"goal_id":%q}`, goal.ID))
	return goal.ID, func(key string) string {
		eventually.Until(w.t(), func() bool { return w.goalTasks(w.t(), goal.ID)[key] != "" }, time.Minute, 10*time.Millisecond, "task %s exists", key)
		return w.goalTasks(w.t(), goal.ID)[key]
	}
}

var partyTools = []string{"", "", "", "", "regular", "regular", "regular", "regular"}

func TestRoomTaskWalk_APingPongOpensARoomThatHoldsTheTaskAndTheDecisionReachesTheSameBuilder(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[pingpong] Add the alpha module")
	alpha := taskOf("alpha")

	first := w.awaitRooms(goalID, 1)[0]
	w.a.ok("lane.hold", `{}`)
	var held boardWaiting
	eventually.Until(t, func() bool {
		held = w.taskOnBoard(alpha)
		return held.State == "changes_requested" && strings.HasPrefix(held.Waiting, "in a war room:")
	}, time.Minute, 10*time.Millisecond, "the task shows its war room")
	require.False(t, held.WaitingNeedsYou, "a war room that talks is not a need")
	require.Equal(t, 2, held.Attempts)
	require.Equal(t, "in a war room: "+first.Topic, held.Waiting)
	require.Equal(t, "review_pingpong", first.Kind)
	require.Equal(t, alpha, first.TaskID)
	require.Equal(t, 2, first.Attempt)
	require.Contains(t, first.Topic, "[pingpong]")
	w.a.ok("lane.resume", `{}`)

	decided := w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "ready_to_ship")

	require.Equal(t, 8, decided.Statements)
	require.Len(t, w.goalRooms(goalID), 1, "one room, and the third attempt opened no other")
	builders := w.startedBy(alpha)
	require.Len(t, builders, 3, "three attempts")
	require.Equal(t, []string{builders[0], builders[0], builders[0]}, builders, "the decision went to the builder who argued it")
	require.Equal(t, builders[0], decided.Parties[0].ID)
	require.Equal(t, partyTools, w.toolsOfRoomTurns(), "the four arguing turns are regular sessions in the task's files, the other four have no built-in tool")
	final := w.taskOnBoard(alpha)
	require.Equal(t, "done", final.State, "the review approved the third attempt and the task merged")
}

func TestRoomTaskWalk_TheFindingThatComesBackAfterTheDecisionOpensAnEscalatedRoomWithNoRunAndTheOwnersDecisionRestartsPastTheAttempts(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[pingpong] [again] Add the alpha module")
	alpha := taskOf("alpha")
	w.awaitRoom(goalID, 1, "decided")

	second := w.awaitRoom(goalID, 2, "escalated")

	require.False(t, second.Conversed)
	require.Contains(t, second.Ending, "already met")
	require.Zero(t, second.Statements)
	require.Empty(t, second.TurnRunID)
	require.Len(t, w.toolsOfRoomTurns(), 8, "the escalated room cost no run")
	var stuck boardWaiting
	eventually.Until(t, func() bool {
		stuck = w.taskOnBoard(alpha)
		return stuck.WaitingNeedsYou
	}, time.Minute, 10*time.Millisecond, "the task needs the owner")
	require.Equal(t, 3, stuck.Attempts)
	require.Equal(t, "needs you: "+second.Ending, stuck.Waiting)

	w.a.ok("room.decide", fmt.Sprintf(`{"room_id":%q,"decision":"Write the file with both parts of the decision."}`, second.ID))
	w.a.awaitGoal(goalID, "ready_to_ship")

	builders := w.startedBy(alpha)
	require.Len(t, builders, 4, "the owner's decision started a fourth attempt past the three")
	require.Equal(t, builders[0], builders[3])
	require.Equal(t, "done", w.taskOnBoard(alpha).State)
	require.Len(t, w.goalRooms(goalID), 2)
}

func TestRoomTaskWalk_AResearchTaskThatIsSentBackTwiceGetsARoomWhoseTurnsHoldNoWebAndNoWriteToolAndItsDecisionReachesTheNextRun(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[pingpong] [research] Compare the rate-limiting algorithms")
	survey := taskOf("survey")

	w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "shipped")

	require.Equal(t, partyTools, w.toolsOfRoomTurns())
	for _, tools := range w.toolsOfRoomTurns() {
		for _, banned := range []string{"WebSearch", "WebFetch", "Write", "Edit", "Bash", "web_fetch"} {
			require.NotContains(t, tools, banned)
		}
	}
	require.Len(t, w.startedBy(survey), 3, "the third run followed the decision and its report was approved")
	require.Equal(t, "done", w.taskOnBoard(survey).State)
}

func TestRoomTaskWalk_AResearchReviewWhoseFindingsShareNoCategoryOpensNoRoom(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[apart] [research] Compare the rate-limiting algorithms")
	survey := taskOf("survey")

	w.a.awaitGoal(goalID, "shipped")

	require.Empty(t, w.goalRooms(goalID))
	require.Len(t, w.startedBy(survey), 3, "two requests for changes in different categories, and the third run passed")
}

func TestRoomTaskWalk_CancellingTheGoalWhileARoomIsEscalatedClosesIt(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, _ := w.startGoal("[pingpong] [again] Add the alpha module")
	w.awaitRoom(goalID, 2, "escalated")

	w.a.ok("goal.cancel", fmt.Sprintf(`{"goal_id":%q}`, goalID))

	closed := w.awaitRoom(goalID, 2, "closed")
	require.Equal(t, "engine", closed.ClosedBy)
	require.Contains(t, []string{"the task was cancelled", "the goal was cancelled"}, closed.Ending)
}

func (w *taskRoomWorld) liveRoomRun(roomID, turn string) (id string, state string) {
	w.t().Helper()
	var desk struct {
		Runs []warRoomRun `json:"runs"`
	}
	w.a.get("/api/v1/snapshot/desk", &desk)
	for _, r := range desk.Runs {
		if strings.HasPrefix(filepath.Base(r.Workspace), "room-"+roomID+"-"+turn) {
			return r.ID, r.State
		}
	}
	return "", ""
}

func (w *taskRoomWorld) awaitStalledTurn(goalID string) (goalRoom, string) {
	w.t().Helper()
	room := w.awaitRooms(goalID, 1)[0]
	var runID string
	eventually.Until(w.t(), func() bool {
		var state string
		runID, state = w.liveRoomRun(room.ID, "4")
		return runID != "" && state != "ended"
	}, 2*time.Minute, 10*time.Millisecond, "turn 4 of the room is live and stalled")
	return room, runID
}

func (w *taskRoomWorld) awaitRunEnded(runID string) {
	w.t().Helper()
	eventually.Until(w.t(), func() bool {
		var found struct {
			Run warRoomRun `json:"run"`
		}
		w.a.get("/api/v1/snapshot/run/"+runID+"?limit=1", &found)
		return found.Run.State == "ended"
	}, time.Minute, 10*time.Millisecond, "the run %s ends", runID)
}

func TestRoomTaskWalk_CancellingTheGoalDuringATurnClosesTheRoomAndStopsTheRun(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, _ := w.startGoal("[pingpong] [stall] Add the alpha module")
	room, runID := w.awaitStalledTurn(goalID)

	w.a.ok("goal.cancel", fmt.Sprintf(`{"goal_id":%q}`, goalID))

	closed := w.awaitRoom(goalID, 1, "closed")
	require.Equal(t, room.ID, closed.ID)
	require.Equal(t, "engine", closed.ClosedBy)
	w.awaitRunEnded(runID)
}

func TestRoomTaskWalk_StartingTheTaskByHandDuringARoomClosesItAndStopsItsLiveTurn(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, taskOf := w.startGoal("[pingpong] [stall] Add the alpha module")
	alpha := taskOf("alpha")
	room, runID := w.awaitStalledTurn(goalID)

	w.a.ok("task.start", fmt.Sprintf(`{"task_id":%q,"persona_id":"carla"}`, alpha))

	closed := w.awaitRoom(goalID, 1, "closed")
	require.Equal(t, room.ID, closed.ID)
	require.Equal(t, "engine", closed.ClosedBy)
	require.Equal(t, "you started the task by hand", closed.Ending)
	w.awaitRunEnded(runID)
}

type failsOnceAfterOpening struct {
	inner interface {
		ReviewSettled(ctx context.Context, t domain.Task, receipts []domain.Receipt) error
		Find(ctx context.Context, f room.Filter) (room.Snapshot, error)
	}
	failed atomic.Bool
}

func (f *failsOnceAfterOpening) ReviewSettled(ctx context.Context, t domain.Task, receipts []domain.Receipt) error {
	err := f.inner.ReviewSettled(ctx, t, receipts)
	if err != nil {
		return err
	}
	found, err := f.inner.Find(ctx, room.Filter{Task: t.ID()})
	if err == nil && len(found.Rooms) > 0 && f.failed.CompareAndSwap(false, true) {
		return errors.New("the engine stopped between the room's write and the task's")
	}
	return err
}

func TestRoomTaskWalk_AnEngineStoppedBetweenTheRoomsWriteAndTheSettleComesBackWithOneRoomAndASettledTask(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	wrapper := &failsOnceAfterOpening{inner: w.b.Room}
	w.b.Verify.WithRooms(wrapper)
	goalID, taskOf := w.startGoal("[pingpong] Add the alpha module")
	alpha := taskOf("alpha")

	room := w.awaitRooms(goalID, 1)[0]
	eventually.Until(t, func() bool { return w.taskOnBoard(alpha).State == "verifying" && wrapper.failed.Load() }, time.Minute, 10*time.Millisecond, "the check stalls with the room already written")
	w.a.ok("task.recheck", fmt.Sprintf(`{"task_id":%q}`, alpha))

	w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "ready_to_ship")
	require.Len(t, w.goalRooms(goalID), 1, "the replay found the room that was written")
	require.Equal(t, room.ID, w.goalRooms(goalID)[0].ID)
	require.Equal(t, "done", w.taskOnBoard(alpha).State)
}

func TestRoomTaskWalk_TheFourthRoomOfAGoalOpensEscalatedWithNoRun(t *testing.T) {
	t.Parallel()
	w := newTaskRoomWorld(t)
	goalID, _ := w.startGoal("[pingpong] [four] Add four modules")

	rooms := w.awaitRooms(goalID, 4)

	var escalated []goalRoom
	for _, r := range rooms {
		if !r.Conversed {
			escalated = append(escalated, r)
		}
	}
	require.Len(t, escalated, 1, "three rooms converse and the fourth does not")
	require.Equal(t, "escalated", escalated[0].State)
	require.Equal(t, "This goal already had 3 war rooms. It is yours to decide.", escalated[0].Ending)
	require.Zero(t, escalated[0].Statements)
	w.a.ok("goal.cancel", fmt.Sprintf(`{"goal_id":%q}`, goalID))
}
