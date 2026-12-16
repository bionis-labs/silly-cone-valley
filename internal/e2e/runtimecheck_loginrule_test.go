package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/internal/eventually"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestRuntimeCheckLoginRule_ALoginPauseIsLeftAloneWhenTheCheckWasBlockedForAnotherReason(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}})
	setFakeCheck(t, f.cfg.Home, "old")
	awaitLoginPause(t, f)
	eventually.Until(t, func() bool { return f.b.Claude.Latest().State() == domain.RuntimeTooOld }, time.Minute, 50*time.Millisecond)

	setFakeCheck(t, f.cfg.Home, "ok")
	require.False(t, f.b.Claude.Check(t.Context()).Blocks())

	require.Equal(t, run.LaneLogin, f.b.Run.Lane().Reason, "the check never saw a login problem, so only the owner confirms this one")
	f.b.Schedule.Kick()
	eventually.Never(t, func() bool { return f.get(t, "a").State != "ready" }, 2*time.Second, 100*time.Millisecond)
}

func TestRuntimeCheckLoginRule_ALoginThatNobodySawIsNotAPositiveOneAndLeavesThePause(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}})
	setFakeCheck(t, f.cfg.Home, "unsigned")
	awaitLoginPause(t, f)
	eventually.Until(t, func() bool { return f.b.Claude.Latest().State() == domain.RuntimeNotSignedIn }, time.Minute, 50*time.Millisecond)

	setFakeCheck(t, f.cfg.Home, "statusempty")
	after := f.b.Claude.Check(t.Context())

	require.False(t, after.Blocks())
	require.False(t, after.SignedIn(), "auth status said nothing about the login")
	require.Equal(t, run.LaneLogin, f.b.Run.Lane().Reason)
}

func TestRuntimeCheckLoginRule_APassingCheckNeverTellsALiveRunToCarryOnWhenThereWasNoLoginPause(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "a"}})
	started, err := f.b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	turns := func() int {
		detail, err := f.b.Run.Detail(t.Context(), started.RunID, 0, 1)
		require.NoError(t, err)
		return detail.Run.Turns
	}
	eventually.Until(t, func() bool { return turns() >= 1 }, time.Minute, 50*time.Millisecond)
	setFakeCheck(t, f.cfg.Home, "unsigned")
	require.True(t, f.b.Claude.Check(t.Context()).Blocks())

	setFakeCheck(t, f.cfg.Home, "ok")
	require.False(t, f.b.Claude.Check(t.Context()).Blocks())

	eventually.Never(t, func() bool { return turns() > 1 }, 2*time.Second, 100*time.Millisecond, "no login was paused, so no run is told that one was confirmed")
}
