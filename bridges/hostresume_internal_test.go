package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestResume_APlanningRunWhosePlanningIsOverIsRefusedWithItsOwnErrorAndStaysStopped(t *testing.T) {
	store := memory.NewStore()
	b := envRecordingBridgesOn(t, store)
	plan := parkIn(t, b, store, "erlich", hostScratchPrefix)

	_, err := b.Run.Resume(t.Context(), plan.String())

	require.ErrorIs(t, err, goal.ErrPlanningOver)
	require.NotErrorIs(t, err, run.ErrPersonaChanged, "the refusal names the planning, not a change of mode")
	detail, err := b.Run.Detail(t.Context(), plan.String(), 0, 1)
	require.NoError(t, err)
	require.Equal(t, "interrupted", detail.Run.State)
}
