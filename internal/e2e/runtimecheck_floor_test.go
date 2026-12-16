package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestRuntimeCheckFloor_ABlockedCheckLeavesGoalTasksReadyAndTheyStartOnceItPassesWithoutAKick(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}, {key: "b"}})
	setFakeCheck(t, f.cfg.Home, "unsigned")
	require.Equal(t, domain.RuntimeNotSignedIn, f.b.Claude.Check(t.Context()).State())

	f.b.Schedule.Kick()

	eventually.Never(t, func() bool { return f.get(t, "a").State != "ready" || f.get(t, "b").State != "ready" }, 2*time.Second, 100*time.Millisecond, "nothing starts while the check blocks")
	for _, key := range []string{"a", "b"} {
		require.Equal(t, "Claude Code is not signed in", f.b.Schedule.Waiting(t.Context())[f.tasks[key]], key)
		require.Equal(t, 0, f.get(t, key).Attempts, "a blocked check burns no attempt of %s", key)
	}
	require.ErrorIs(t, f.b.Run.CanStart("erlich"), run.ErrRuntimeUnusable)

	setFakeCheck(t, f.cfg.Home, "ok")
	require.False(t, f.b.Claude.Check(t.Context()).Blocks())

	f.awaitLive(t, "a")
	f.awaitLive(t, "b")
	require.Empty(t, f.b.Schedule.Waiting(t.Context()))
}
