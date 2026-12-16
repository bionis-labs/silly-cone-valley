package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sqlite"
	"github.com/bionis-labs/silly-cone-valley/internal/contract"
)

func saveWorkSet(t *testing.T, s *sqlite.Store, w contract.WorkSet) {
	t.Helper()
	require.NoError(t, s.SaveProject(t.Context(), w.Project))
	require.NoError(t, s.SaveTask(t.Context(), w.Task))
	require.NoError(t, s.SaveReceipt(t.Context(), w.Receipt, w.Receipt.Recorded()))
}

func TestStore_ProjectsTasksAndReceiptsSurviveAReopen(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	w := contract.SampleWorkSet(t)
	saveWorkSet(t, first, w)
	require.NoError(t, first.Close())

	second := open(t, path)
	task, err := second.GetTask(t.Context(), w.Task.ID())
	require.NoError(t, err)
	receipts, err := second.Receipts(t.Context(), w.Task.ID())
	require.NoError(t, err)

	require.Equal(t, w.Task, task)
	require.Equal(t, []domain.Receipt{w.Receipt}, receipts)
	require.NoError(t, second.VerifyChain(t.Context()))
}

func TestStore_TheTaskColumnIsNotPartOfTheHashChain(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	saveWorkSet(t, s, contract.SampleWorkSet(t))

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET task_id = 'edited' WHERE task_id IS NOT NULL`)

	require.NoError(t, err)
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_ARefusedSaveLeavesNoTaskBehind(t *testing.T) {
	s := open(t, newPath(t))
	w := contract.SampleWorkSet(t)

	err := s.SaveTask(t.Context(), w.Task)

	require.ErrorIs(t, err, domain.ErrNotFound)
	board, err := s.Board(t.Context())
	require.NoError(t, err)
	require.Empty(t, board.Tasks)
}

func TestStore_TheGoalColumnIsNotPartOfTheHashChain(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	w := contract.SampleWorkSet(t)
	require.NoError(t, s.SaveProject(t.Context(), w.Project))
	goal := contract.SampleGoal(t)
	require.NoError(t, s.SaveGoal(t.Context(), goal, contract.SampleGoalEvents(t)...))

	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET goal_id = 'edited' WHERE goal_id IS NOT NULL`)

	require.NoError(t, err)
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_GoalsGoalTasksAndReviewReceiptsSurviveAReopen(t *testing.T) {
	path := newPath(t)
	first, err := sqlite.Open(t.Context(), path)
	require.NoError(t, err)
	w := contract.SampleGoalWorkSet(t)
	require.NoError(t, first.SaveProject(t.Context(), w.Project))
	require.NoError(t, first.SaveGoal(t.Context(), w.Goal))
	require.NoError(t, first.SaveTask(t.Context(), w.Task))
	require.NoError(t, first.SaveReceipt(t.Context(), w.Receipt, w.Receipt.Recorded()))
	require.NoError(t, first.Close())

	second := open(t, path)
	goal, err := second.GetGoal(t.Context(), w.Goal.ID())
	require.NoError(t, err)
	task, err := second.GetTask(t.Context(), w.Task.ID())
	require.NoError(t, err)
	receipts, err := second.Receipts(t.Context(), w.Task.ID())
	require.NoError(t, err)

	require.Equal(t, w.Goal, goal)
	require.Equal(t, w.Task, task)
	require.Equal(t, []domain.Receipt{w.Receipt}, receipts)
	require.NoError(t, second.VerifyChain(t.Context()))
}
