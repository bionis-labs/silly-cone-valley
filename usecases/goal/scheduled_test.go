package goal_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSubmitScheduled_TheSameIdNeverMakesASecondGoal(t *testing.T) {
	r := newRig(t)
	id := domain.GoalID("0a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09")
	schedule := domain.ScheduleID("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01")

	require.NoError(t, r.svc.SubmitScheduled(t.Context(), id, r.project.ID(), "Fix the errors", schedule))
	require.NoError(t, r.svc.SubmitScheduled(t.Context(), id, r.project.ID(), "Fix the errors again", schedule))

	views, err := r.svc.List(t.Context())
	require.NoError(t, err)
	require.Len(t, views.Goals, 1)
	require.Equal(t, schedule.String(), views.Goals[0].Schedule)
	require.Equal(t, "Fix the errors", views.Goals[0].Brief)
	open, err := r.svc.OpenScheduled(t.Context(), schedule, "")
	require.NoError(t, err)
	require.True(t, open)
	open, err = r.svc.OpenScheduled(t.Context(), schedule, id)
	require.NoError(t, err)
	require.False(t, open)
	_, err = r.svc.Cancel(t.Context(), id.String())
	require.NoError(t, err)
	open, err = r.svc.OpenScheduled(t.Context(), schedule, "")
	require.NoError(t, err)
	require.False(t, open)
}

func TestHasProject_AnUnknownProjectIsNotThereAndThatIsNoError(t *testing.T) {
	r := newRig(t)

	there, err := r.svc.HasProject(t.Context(), r.project.ID())
	require.NoError(t, err)
	require.True(t, there)
	there, err = r.svc.HasProject(t.Context(), "11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	require.False(t, there)
}
