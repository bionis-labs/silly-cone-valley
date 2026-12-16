package e2e_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestFloorWalk_ACancelWhileTheGoalIsBeingPushedIsRefusedBecauseItSharesTheShipClaimAndWorksAfterTheRelease(t *testing.T) {
	t.Parallel()
	f := newFloor(t, []floorTask{{key: "x"}})
	release, held := f.b.Integrate.HoldShip(f.goal)
	require.True(t, held)

	_, err := f.b.Goal.Cancel(t.Context(), f.goal.String())

	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "being pushed right now")
	release()
	view, err := f.b.Goal.Cancel(t.Context(), f.goal.String())
	require.NoError(t, err)
	require.Equal(t, "cancelled", view.State)
}
