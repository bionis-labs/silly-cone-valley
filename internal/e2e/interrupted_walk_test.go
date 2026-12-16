package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
)

func (f *floor) runEvents(t *testing.T, key, name string) int {
	t.Helper()
	detail, err := f.b.Run.Detail(t.Context(), f.get(t, key).Run, 0, 1000)
	require.NoError(t, err)
	n := 0
	for _, e := range detail.Events {
		if e.Event.EventName() == name {
			n++
		}
	}
	return n
}

func (f *floor) runState(t *testing.T, key string) string {
	t.Helper()
	detail, err := f.b.Run.Detail(t.Context(), f.get(t, key).Run, 0, 1)
	require.NoError(t, err)
	return detail.Run.State
}

func TestFloorWalk_AGoalBuilderWhoseCliExitsIsResumedByTheSchedulerOnTheSameRunAndFinishesTheTask(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")

	require.NoError(t, f.b.Run.Send(t.Context(), first.Run, "fake:crash"))

	eventually.Until(t, func() bool { return f.runEvents(t, "x", "run.resumed") == 1 }, time.Minute, 50*time.Millisecond, "the scheduler resumes the run, its state is %s", f.runState(t, "x"))
	f.awaitLive(t, "x")
	require.Equal(t, 1, f.runEvents(t, "x", "run.interrupted"))
	require.Equal(t, first.Run, f.get(t, "x").Run, "the same run, not a new attempt")
	require.Equal(t, 1, f.get(t, "x").Attempts)
	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
}

func TestFloorWalk_AGoalBuilderWhoseRunWasLeftByAnEngineRestartIsResumedByTheSchedulerAndFinishesTheTask(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	f.b.Schedule.Kick()
	first := f.awaitLive(t, "x")

	f.restart(t)

	eventually.Until(t, func() bool { return f.runEvents(t, "x", "run.resumed") == 1 }, time.Minute, 50*time.Millisecond, "the run comes back by itself, it is %s", f.runState(t, "x"))
	f.awaitLive(t, "x")
	require.Equal(t, first.Run, f.get(t, "x").Run)
	require.Equal(t, 1, f.get(t, "x").Attempts)
	f.deliver(t, "x", "x.txt")
	f.awaitState(t, "x", "done")
}

func TestFloorWalk_AGoalBuilderWhoseCliKeepsExitingAsksTheOwnerAfterThreeResumes(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}}, "SCV_FAKE_CLAUDE=crash")
	f.b.Schedule.Kick()
	first := f.awaitState(t, "x", "active")

	eventually.Until(t, func() bool { return f.b.Schedule.Waiting(t.Context())[f.tasks["x"]] == schedule.StoppedRunNeedsYou }, 2*time.Minute, 100*time.Millisecond, "the owner is asked, the reason is %q", f.b.Schedule.Waiting(t.Context())[f.tasks["x"]])
	require.Equal(t, "active", f.get(t, "x").State)
	require.Equal(t, first.Run, f.get(t, "x").Run)
	require.Equal(t, 3, f.runEvents(t, "x", "run.resumed"))
	eventually.Never(t, func() bool { return f.runEvents(t, "x", "run.resumed") > 3 }, 4*time.Second, 100*time.Millisecond, "no fourth resume")
}
