package goal_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (r *rig) idle(t *testing.T) bool {
	t.Helper()
	called := false
	ran, err := r.svc.WhileNotPlanning(t.Context(), func() error {
		called = true
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, ran, called, "the function runs exactly when the gate says it ran")
	return ran
}

func TestWhileNotPlanning_RunsWhenNoGoalExists(t *testing.T) {
	r := newRig(t)

	require.True(t, r.idle(t))
}

func TestWhileNotPlanning_RefusesWhileAGoalIsPlanning(t *testing.T) {
	r := newRig(t)
	r.runs.blocked = run.ErrRunBusy
	r.submit(t)

	require.False(t, r.idle(t))
}

func TestWhileNotPlanning_RunsAgainOnceThePlanWaitsForTheOwner(t *testing.T) {
	r := newRig(t)
	r.proposed(t)

	require.True(t, r.idle(t), "a plan that waits for the owner does not need the host")
}

func TestWhileNotPlanning_RefusesWhileAPlanIsHeldAndRunsOnceItIsApproved(t *testing.T) {
	h := newHoldRig(t)
	view := h.held(t)

	require.False(t, h.idle(t))

	_, err := h.svc.Approve(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, h.idle(t))
	require.Equal(t, domain.GoalStateRunning, h.goalState(t, view.ID).State())
}
