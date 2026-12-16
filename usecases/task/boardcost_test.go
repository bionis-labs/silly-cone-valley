package task_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type historySpy struct {
	task.Repository
	reads atomic.Int64
}

func (s *historySpy) TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error) {
	s.reads.Add(1)
	return s.Repository.TaskHistory(ctx, id, after, limit)
}

func TestBoard_ReadsNoTaskHistoryAndTellsTheSameTimesAsEachTaskPage(t *testing.T) {
	r := newRig(t)
	spy := &historySpy{Repository: memory.NewStore()}
	r.svc = task.New(spy, r.git, r.env)
	var ids []string
	for n := range 60 {
		r.env.now = minute(n)
		view := r.draft(t)
		ids = append(ids, view.ID)
		if n%3 == 0 {
			r.env.now = minute(n + 100)
			_, err := r.svc.MakeReady(t.Context(), view.ID)
			require.NoError(t, err)
		}
		if n%6 == 0 {
			r.env.now = minute(n + 200)
			_, err := r.svc.Defer(t.Context(), view.ID)
			require.NoError(t, err)
		}
	}
	spy.reads.Store(0)

	board, err := r.svc.Board(t.Context())

	require.NoError(t, err)
	require.Len(t, board.Tasks, 60)
	require.Zero(t, spy.reads.Load(), "the board is one read, whatever the histories hold")
	for _, view := range board.Tasks {
		page, err := r.svc.Get(t.Context(), view.ID)
		require.NoError(t, err)
		require.True(t, page.StateSince.Equal(view.StateSince), "task %s: board %s, page %s", view.ID, view.StateSince, page.StateSince)
		require.False(t, view.StateSince.IsZero())
	}
	require.Equal(t, int64(len(ids)), spy.reads.Load(), "only the one-task page reads a history")
	require.True(t, minute(206).Equal(stateOf(board, ids[6]).StateSince))
	require.True(t, minute(1).Equal(stateOf(board, ids[1]).StateSince))
}

func stateOf(board task.BoardView, id string) task.TaskView {
	for _, view := range board.Tasks {
		if view.ID == id {
			return view
		}
	}
	return task.TaskView{}
}
