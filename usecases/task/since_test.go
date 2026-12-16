package task_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func minute(n int) time.Time {
	return time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Minute)
}

func (r *rig) sinceOf(t *testing.T, id string) time.Time {
	t.Helper()
	board, err := r.svc.Board(t.Context())
	require.NoError(t, err)
	for _, view := range board.Tasks {
		if view.ID == id {
			got, err := r.svc.Get(t.Context(), id)
			require.NoError(t, err)
			require.True(t, view.StateSince.Equal(got.StateSince), "the board and the task page tell the same time")
			return view.StateSince
		}
	}
	t.Fatalf("task %s is not on the board", id)
	return time.Time{}
}

func TestStateSince_FollowsTheLastChangeOfStateAndNotTheEditsInBetween(t *testing.T) {
	r := newRig(t)
	r.env.now = minute(0)
	view := r.draft(t)
	require.True(t, minute(0).Equal(r.sinceOf(t, view.ID)), "created")

	r.env.now = minute(1)
	_, err := r.svc.MakeReady(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, minute(1).Equal(r.sinceOf(t, view.ID)), "made ready")

	r.env.now = minute(2)
	_, err = r.svc.EditTask(t.Context(), task.EditTaskInput{TaskID: view.ID, Contract: goodContract()})
	require.NoError(t, err)
	require.True(t, minute(1).Equal(r.sinceOf(t, view.ID)), "an edit leaves the state as it was")

	r.env.now = minute(3)
	_, err = r.svc.Defer(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, minute(3).Equal(r.sinceOf(t, view.ID)), "deferred")

	r.env.now = minute(10)
	_, err = r.svc.Undefer(t.Context(), view.ID)
	require.NoError(t, err)
	require.True(t, minute(10).Equal(r.sinceOf(t, view.ID)), "brought back")
}

func TestStateSince_CountsFromStartSubmitAndSendBackOfATaskTheWorkServiceMoves(t *testing.T) {
	r := newRig(t)
	r.env.now = minute(0)
	view := r.draft(t)
	_, err := r.svc.MakeReady(t.Context(), view.ID)
	require.NoError(t, err)
	id, err := domain.ParseTaskID(view.ID)
	require.NoError(t, err)
	profile := codeProfile(t)
	base, _ := domain.ParseGitHash(commitA)
	subject, _ := domain.ParseSubject(commitB, treeB)
	run := domain.RunID("11111111-1111-4111-8111-111111111111")
	checklist := []domain.ChecklistEntry{{Criterion: "a1", Met: true, Evidence: "x"}, {Criterion: "a2", Met: true, Evidence: "y"}}

	move := func(minutes int, change func(domain.Task, time.Time) (domain.Task, []domain.Event, error)) {
		_, err := r.store.UpdateTask(t.Context(), id, func(current domain.Task) (domain.Task, []domain.Event, error) {
			return change(current, minute(minutes))
		})
		require.NoError(t, err)
	}
	move(5, func(current domain.Task, at time.Time) (domain.Task, []domain.Event, error) {
		return current.Start("erlich", run, domain.NewPin([]domain.RootCommit{{Root: "repo", Commit: base}}), at)
	})
	require.True(t, minute(5).Equal(r.sinceOf(t, view.ID)), "started")

	move(20, func(current domain.Task, at time.Time) (domain.Task, []domain.Event, error) {
		return current.Submit(run, subject, checklist, at)
	})
	require.True(t, minute(20).Equal(r.sinceOf(t, view.ID)), "submitted")

	failing, err := domain.NewReceipt(id, profile.Gates()[0].ID(), subject, domain.VerdictFail, nil, minute(21), minute(24))
	require.NoError(t, err)
	move(25, func(current domain.Task, at time.Time) (domain.Task, []domain.Event, error) {
		return current.Settle(profile, []domain.Receipt{failing}, at)
	})
	require.True(t, minute(25).Equal(r.sinceOf(t, view.ID)), "sent back")
}

func TestStateSince_TwoTasksKeepTheirOwnTimes(t *testing.T) {
	r := newRig(t)
	r.env.now = minute(0)
	first := r.draft(t)
	r.env.now = minute(7)
	second := r.draft(t)

	require.True(t, minute(0).Equal(r.sinceOf(t, first.ID)))
	require.True(t, minute(7).Equal(r.sinceOf(t, second.ID)))
}
