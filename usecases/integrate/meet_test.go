package integrate_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/integrate"
)

func meetRig(t *testing.T) (*rig, domain.Task) {
	t.Helper()
	r := newRig(t)
	return r, r.verifiedTask(t, r.runningGoal(t, goalUID, 1), 1)
}

func TestMeet_WorkThatMergesCleanlyMovesItsBaseToTheNewestGoalAndMovesNoBranch(t *testing.T) {
	r, task := meetRig(t)

	met, err := r.svc.Meet(t.Context(), task, task.Delivery().Roots())

	require.NoError(t, err)
	require.Empty(t, met.Report)
	require.Equal(t, hash(rootCommit), met.Pin.Base(""))
	require.Equal(t, task.Delivery().Roots(), met.Delivered)
	require.Equal(t, hash(rootCommit), r.git.requests[0].Base)
	require.Empty(t, r.git.named("advance"))
	require.Equal(t, task, r.task(t, 1), "looking writes nothing")
}

func TestMeet_AConflictIsReportedWithTheFilesAndTheCommitToMerge(t *testing.T) {
	r, task := meetRig(t)
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{Conflicts: []string{"src/a.go"}, Report: "CONFLICT (content)"}, nil
	}

	met, err := r.svc.Meet(t.Context(), task, task.Delivery().Roots())

	require.NoError(t, err)
	for _, want := range []string{"- src/a.go", "CONFLICT (content)", "git merge " + hash(rootCommit).String()} {
		require.Contains(t, met.Report, want)
	}
}

func TestMeet_WorkTheGoalAlreadyHoldsIsNoChange(t *testing.T) {
	r, task := meetRig(t)
	r.git.held[task.Submitted().Commit()] = true

	met, err := r.svc.Meet(t.Context(), task, task.Delivery().Roots())

	require.NoError(t, err)
	require.False(t, met.Delivered[0].Changed())
	require.Equal(t, task.Pin(), met.Pin)
}

func TestMeet_ABranchThatMovesMeanwhileAsksForAnotherHandInAndAGitErrorIsNotTheAgentsFault(t *testing.T) {
	r, task := meetRig(t)
	r.git.moved[task.ID()] = true
	_, err := r.svc.Meet(t.Context(), task, task.Delivery().Roots())
	require.ErrorIs(t, err, domain.ErrConflict)

	r.git.moved[task.ID()] = false
	r.git.merge = func(domain.GoalID, domain.TaskID, domain.Subject) (integrate.MergeResult, error) {
		return integrate.MergeResult{}, errors.New("disk full")
	}
	_, err = r.svc.Meet(t.Context(), task, task.Delivery().Roots())
	require.ErrorContains(t, err, "disk full")
	require.NotErrorIs(t, err, domain.ErrConflict)
}
