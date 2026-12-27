package e2e_test

import (
	"context"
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

func newPairRoomWorld(t *testing.T, rounds string) *taskRoomWorld {
	t.Helper()
	dir := t.TempDir()
	barrier := filepath.Join(dir, "barrier")
	require.NoError(t, os.MkdirAll(barrier, 0o755))
	args := filepath.Join(dir, "room-args.jsonl")
	handIns := ""
	if rounds != "" {
		handIns = t.TempDir() + "," + rounds
	}
	rw := newScenarioWorld(t, "warroom", nil, nil, "SCV_FAKE_ROOM_ARGS_FILE="+args, "SCV_FAKE_ONCE_FILE="+filepath.Join(dir, "once"), "SCV_FAKE_BARRIER="+barrier+",2", "SCV_FAKE_HANDINS="+handIns)
	return &taskRoomWorld{researchWorld: rw, roomArgs: args}
}

type openerRoom struct {
	goalRoom
	OtherTaskID string `json:"other_task_id"`
}

func (w *taskRoomWorld) openerRooms(goalID string) []openerRoom {
	w.t().Helper()
	var listing struct {
		Rooms []openerRoom `json:"rooms"`
	}
	w.a.get("/api/v1/snapshot/rooms?goal="+goalID, &listing)
	slices.Reverse(listing.Rooms)
	return listing.Rooms
}

func (w *taskRoomWorld) taskEvents(id string) []domain.Event {
	w.t().Helper()
	history, err := w.store.TaskHistory(w.t().Context(), domain.TaskID(id), 0, 1000)
	require.NoError(w.t(), err)
	events := make([]domain.Event, len(history))
	for i, e := range history {
		events[i] = e.Event
	}
	return events
}

func (w *taskRoomWorld) mergeFailures(id string) []domain.TaskMergeFailed {
	w.t().Helper()
	var failures []domain.TaskMergeFailed
	for _, e := range w.taskEvents(id) {
		if failed, ok := e.(domain.TaskMergeFailed); ok {
			failures = append(failures, failed)
		}
	}
	return failures
}

func TestRoomOpenersWalk_ABuildersBlockThatNamesAnotherTaskOpensARoomBetweenTheTwoBuildersAndTheDecisionRestartsTheBlockedTaskWithNoBlocker(t *testing.T) {
	t.Parallel()
	w := newPairRoomWorld(t, "")
	goalID, taskOf := w.startGoal("[block] Add the alpha and gamma modules")
	alpha, gamma := taskOf("alpha"), taskOf("gamma")

	var first openerRoom
	eventually.Until(t, func() bool {
		rooms := w.openerRooms(goalID)
		if len(rooms) > 0 {
			first = rooms[0]
		}
		return len(rooms) > 0
	}, 2*time.Minute, 10*time.Millisecond, "the block opens a room")
	w.a.ok("lane.hold", `{}`)
	var held boardWaiting
	eventually.Until(t, func() bool {
		held = w.taskOnBoard(gamma)
		return held.State == "ready" && strings.HasPrefix(held.Waiting, "in a war room: ")
	}, time.Minute, 10*time.Millisecond, "the blocked task shows its war room instead of the builder's block")
	require.False(t, held.WaitingNeedsYou)
	w.a.ok("lane.resume", `{}`)

	require.Equal(t, "work_block", first.Kind)
	require.Equal(t, gamma, first.TaskID)
	require.Equal(t, alpha, first.OtherTaskID)
	require.Equal(t, 1, first.Attempt)
	require.True(t, first.Conversed)
	require.Contains(t, first.Topic, "[block]")
	decided := w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "ready_to_ship")

	require.Equal(t, 8, decided.Statements)
	gammaBuilders, alphaBuilders := w.startedBy(gamma), w.startedBy(alpha)
	require.Len(t, gammaBuilders, 2, "the block, then the restart after the decision")
	require.Equal(t, gammaBuilders[0], gammaBuilders[1], "the decision went to the builder who argued it")
	require.Equal(t, gammaBuilders[0], decided.Parties[0].ID, "party A is the blocked task's builder")
	require.Equal(t, alphaBuilders[0], decided.Parties[1].ID, "party B is the builder of the named task")
	require.NotEqual(t, decided.Parties[0].ID, decided.Parties[1].ID)
	require.Len(t, w.openerRooms(goalID), 1)
	final := w.taskOnBoard(gamma)
	require.Equal(t, "done", final.State, "the restarted task carried the decision, built and merged")
	var blocks, restarts int
	for _, e := range w.taskEvents(gamma) {
		switch e.(type) {
		case domain.TaskBlocked:
			blocks++
		case domain.TaskStarted:
			restarts++
		}
	}
	require.Equal(t, 1, blocks, "the second run did not block again")
	require.Equal(t, 2, restarts)
}

func TestRoomOpenersWalk_DeferringTheBlockedTaskWhileItsRoomTalksClosesTheRoomAndStopsTheTurn(t *testing.T) {
	t.Parallel()
	w := newPairRoomWorld(t, "")
	goalID, taskOf := w.startGoal("[block] [stall] Add the alpha and gamma modules")
	gamma := taskOf("gamma")
	room, runID := w.awaitStalledTurn(goalID)

	w.a.ok("task.defer", fmt.Sprintf(`{"task_id":%q}`, gamma))

	closed := w.awaitRoom(goalID, 1, "closed")
	require.Equal(t, room.ID, closed.ID)
	require.Equal(t, "engine", closed.ClosedBy)
	require.Equal(t, "you deferred the task", closed.Ending)
	w.awaitRunEnded(runID)
	require.Equal(t, "deferred", w.taskOnBoard(gamma).State)
}

func TestRoomOpenersWalk_TheSecondMergeConflictInARowOpensARoomBetweenTheTwoBuildersAndTheDecisionReachesTheAttemptThatMerges(t *testing.T) {
	t.Parallel()
	w := newPairRoomWorld(t, "3,2")
	goalID, taskOf := w.startGoal("[conflict] Add the alpha and gamma modules")
	tasks := []string{taskOf("alpha"), taskOf("gamma"), taskOf("delta")}

	opened := w.awaitRooms(goalID, 1)[0]
	stuck, other := opened.TaskID, w.openerRooms(goalID)[0].OtherTaskID
	decided := w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "ready_to_ship")

	require.Equal(t, "merge_conflict", opened.Kind)
	require.Subset(t, tasks, []string{stuck, other})
	require.NotEqual(t, stuck, other)
	require.Contains(t, opened.Topic, "[conflict]")
	require.Equal(t, 2, opened.Attempt, "the first conflict sent the task back with the report and no room")
	require.Len(t, w.goalRooms(goalID), 1)
	failures := w.mergeFailures(stuck)
	require.Len(t, failures, 2, "two conflicted merges in a row")
	for _, failure := range failures {
		require.Equal(t, []string{"shared.txt"}, failure.Conflicts)
		require.Contains(t, failure.Report, "git merge", "the report is today's, the builder is told to run git merge")
	}
	builders := w.startedBy(stuck)
	require.Len(t, builders, 3)
	require.Equal(t, []string{builders[0], builders[0], builders[0]}, builders, "the decision went to the builder who argued it")
	require.Equal(t, builders[0], decided.Parties[0].ID)
	require.Equal(t, w.startedBy(other)[0], decided.Parties[1].ID, "party B built the task that merged in between")
	require.Equal(t, 8, decided.Statements)
	require.Equal(t, "done", w.taskOnBoard(stuck).State, "the third attempt carried the decision and merged")
	for _, id := range tasks {
		require.Equal(t, "done", w.taskOnBoard(id).State)
	}

	roomOpened := w.roomOpenedSeq(opened.ID)
	var failureSeqs []uint64
	history, err := w.store.TaskHistory(t.Context(), domain.TaskID(stuck), 0, 1000)
	require.NoError(t, err)
	for _, entry := range history {
		if _, ok := entry.Event.(domain.TaskMergeFailed); ok {
			failureSeqs = append(failureSeqs, entry.Seq)
		}
	}
	require.Len(t, failureSeqs, 2)
	require.Greater(t, roomOpened, failureSeqs[0], "no room after the first conflict")
	require.Less(t, roomOpened, failureSeqs[1], "the room is written before the second send-back")
}

func (w *taskRoomWorld) roomOpenedSeq(id string) uint64 {
	w.t().Helper()
	history, err := w.store.RoomHistory(w.t().Context(), domain.RoomID(id), 0, 10)
	require.NoError(w.t(), err)
	require.NotEmpty(w.t(), history)
	return history[0].Seq
}

type failsOnceAfterTheConflictRoom struct {
	inner interface {
		MergeConflict(ctx context.Context, task, other domain.Task, root domain.RootID, tip domain.GitHash, conflicts []string, report string) error
		Find(ctx context.Context, f room.Filter) (room.Snapshot, error)
	}
	failed atomic.Bool
}

func (f *failsOnceAfterTheConflictRoom) MergeConflict(ctx context.Context, task, other domain.Task, root domain.RootID, tip domain.GitHash, conflicts []string, report string) error {
	if err := f.inner.MergeConflict(ctx, task, other, root, tip, conflicts, report); err != nil {
		return err
	}
	found, err := f.inner.Find(ctx, room.Filter{Task: task.ID()})
	if err == nil && len(found.Rooms) > 0 && f.failed.CompareAndSwap(false, true) {
		return errors.New("the engine stopped between the room's write and the task's send-back")
	}
	return err
}

func TestRoomOpenersWalk_AnEngineStoppedBetweenTheConflictRoomsWriteAndTheSendBackComesBackWithOneRoomAndATaskThatIsSentBack(t *testing.T) {
	t.Parallel()
	w := newPairRoomWorld(t, "3,2")
	wrapper := &failsOnceAfterTheConflictRoom{inner: w.b.Room}
	w.b.Integrate.WithRooms(wrapper)
	goalID, taskOf := w.startGoal("[conflict] Add the alpha and gamma modules")
	opened := w.awaitRooms(goalID, 1)[0]
	eventually.Until(t, func() bool {
		return wrapper.failed.Load() && len(w.mergeFailures(opened.TaskID)) == 1 && w.taskOnBoard(opened.TaskID).State == "verified"
	}, time.Minute, 10*time.Millisecond, "the merge stalls with the room already written and the second send-back not written")
	w.a.ok("task.recheck", fmt.Sprintf(`{"task_id":%q}`, opened.TaskID))

	w.awaitRoom(goalID, 1, "decided")
	w.a.awaitGoal(goalID, "ready_to_ship")
	require.Len(t, w.goalRooms(goalID), 1, "the replay found the room that was written")
	require.Equal(t, opened.ID, w.goalRooms(goalID)[0].ID)
	require.Len(t, w.mergeFailures(opened.TaskID), 2)
	for _, key := range []string{"alpha", "gamma", "delta"} {
		require.Equal(t, "done", w.taskOnBoard(taskOf(key)).State)
	}
}
