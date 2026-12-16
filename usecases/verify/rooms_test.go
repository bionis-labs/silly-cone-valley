package verify_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type recordingRooms struct {
	mu       sync.Mutex
	repo     task.Repository
	calls    []domain.Task
	receipts [][]domain.Receipt
	states   []domain.TaskState
	err      error
}

func (f *recordingRooms) ReviewSettled(ctx context.Context, t domain.Task, receipts []domain.Receipt) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	stored, err := f.repo.GetTask(ctx, t.ID())
	if err != nil {
		return err
	}
	f.calls, f.receipts, f.states = append(f.calls, t), append(f.receipts, receipts), append(f.states, stored.State())
	return f.err
}

func TestVerify_TheRoomIsAskedAfterTheReviewReceiptIsKeptAndBeforeTheTaskIsSettled(t *testing.T) {
	r := newRig(t)
	r.reviewer.verdict = changesRequested(t)
	rooms := &recordingRooms{repo: r.store}
	r.svc.WithRooms(rooms)

	got, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Len(t, rooms.calls, 1)
	require.Equal(t, []domain.TaskState{domain.TaskStateVerifying}, rooms.states, "the room is written before the stuck state is")
	last := rooms.receipts[0][len(rooms.receipts[0])-1]
	require.Equal(t, domain.ReviewChangesRequested, last.Review().Verdict(), "the room sees the review that was just given")
	stored, err := r.store.Receipts(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Contains(t, receiptIDs(stored), last.ID(), "and that receipt is already kept")
}

func receiptIDs(receipts []domain.Receipt) []string {
	ids := make([]string, len(receipts))
	for i, r := range receipts {
		ids[i] = r.ID()
	}
	return ids
}

func TestVerify_ARoomThatCannotBeWrittenStallsTheCheckAndTheTaskIsNeverSettledWithoutIt(t *testing.T) {
	r := newRig(t)
	r.reviewer.verdict = changesRequested(t)
	rooms := &recordingRooms{repo: r.store, err: errors.New("the disk is full")}
	r.svc.WithRooms(rooms)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.ErrorContains(t, err, "the disk is full")
	require.Equal(t, domain.TaskStateVerifying, r.stored(t).State())
	history, err := r.store.TaskHistory(t.Context(), r.task.ID(), 0, 100)
	require.NoError(t, err)
	stalled, ok := history[len(history)-1].Event.(domain.TaskCheckStalled)
	require.True(t, ok, "the task history ends with the stalled check")
	require.Contains(t, stalled.Reason, "the disk is full")

	rooms.err = nil
	got, err := r.svc.Verify(t.Context(), r.task.ID())
	require.NoError(t, err)
	require.Equal(t, domain.TaskStateChangesRequested, got.State())
	require.Equal(t, 1, r.reviewer.calls(), "the retry asks the room again and does not review again")
	require.Len(t, rooms.calls, 2)
}

func TestVerify_ARoomIsNotAskedWhenAnEarlierGateFailedAndNoReviewRan(t *testing.T) {
	r := newRig(t)
	r.checker.failing = "checklist"
	rooms := &recordingRooms{repo: r.store}
	r.svc.WithRooms(rooms)

	_, err := r.svc.Verify(t.Context(), r.task.ID())

	require.NoError(t, err)
	require.Empty(t, rooms.calls)
}
