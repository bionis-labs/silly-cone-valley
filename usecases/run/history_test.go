package run_test

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func TestOpenApproval_FindsTheOpenCardByIdAndNothingElse(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("git clean -fd"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	id, err := domain.ParseApprovalID(card.ID)
	require.NoError(t, err)

	found, ok, err := r.svc.OpenApproval(t.Context(), id)
	_, unknownOK, unknownErr := r.svc.OpenApproval(t.Context(), "99999999-9999-4999-8999-999999999999")

	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "erlich", found.PersonaID)
	require.Equal(t, card, found.Approval)
	require.NoError(t, unknownErr)
	require.False(t, unknownOK)
	require.NoError(t, r.svc.Decide(t.Context(), card.ID, run.DecideInput{Decision: "deny"}))
	_, afterOK, afterErr := r.svc.OpenApproval(t.Context(), id)
	require.NoError(t, afterErr)
	require.False(t, afterOK, "a decided card is no longer open")
}

type listCounter struct {
	run.Repository
	lists atomic.Int64
	full  atomic.Int64
}

func (l *listCounter) Runs(ctx context.Context) (run.RunsSnapshot, error) {
	l.lists.Add(1)
	l.full.Add(1)
	return l.Repository.Runs(ctx)
}

func (l *listCounter) LiveRuns(ctx context.Context) (run.RunsSnapshot, error) {
	l.lists.Add(1)
	return l.Repository.LiveRuns(ctx)
}

func TestOpenApproval_ReadsTheOneRunAndNeverListsRuns(t *testing.T) {
	r := newRig(t)
	view, session := r.goLive(t, "erlich")
	r.ask(t.Context(), session, "toolu_1", "Bash", bashInput("git clean -fd"))
	card := r.openCards(t, view.ID, 1).Approvals[0]
	counted := &listCounter{Repository: r.store}
	svc := run.New(counted, r.rt, r.ws, r.env)
	id, err := domain.ParseApprovalID(card.ID)
	require.NoError(t, err)

	_, ok, err := svc.OpenApproval(t.Context(), id)

	require.NoError(t, err)
	require.True(t, ok)
	require.Zero(t, counted.lists.Load())
}

func TestHistory_ListsEndedRunsNewestFirstInPagesAndByPersona(t *testing.T) {
	r := newRig(t)
	var ids []string
	for _, persona := range []string{"erlich", "jared", "erlich"} {
		view, _ := r.goLive(t, persona)
		require.NoError(t, r.svc.Stop(t.Context(), view.ID))
		ids = append(ids, view.ID)
	}

	first, err := r.svc.History(t.Context(), "", 0, 2)
	require.NoError(t, err)
	rest, err := r.svc.History(t.Context(), "", first.Next, 2)
	require.NoError(t, err)
	mine, err := r.svc.History(t.Context(), "erlich", 0, 0)
	require.NoError(t, err)

	require.Equal(t, []string{ids[2], ids[1]}, []string{first.Runs[0].ID, first.Runs[1].ID})
	require.Equal(t, []string{ids[0]}, []string{rest.Runs[0].ID})
	require.Zero(t, rest.Next)
	require.Equal(t, []string{ids[2], ids[0]}, []string{mine.Runs[0].ID, mine.Runs[1].ID})
}
