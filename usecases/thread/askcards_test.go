package thread_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type fakeAskCards struct {
	cards map[domain.PersonaID][]thread.AskCard
	err   error
}

func (f fakeAskCards) Cards(_ context.Context, persona domain.PersonaID) ([]thread.AskCard, error) {
	return f.cards[persona], f.err
}

func TestThread_AnAskIsAMarkerWhereItWasAskedWithItsKindTitleAndState(t *testing.T) {
	r := newRig(t)
	run1 := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	reader := fakeReader{
		runs:   []run.RunView{{ID: run1, PersonaID: "dinesh"}},
		events: map[string][]feed.Entry{run1: {said(1, run1, domain.RoleAssistant, "started"), said(5, run1, domain.RoleOwner, "Postgres, please.")}},
	}
	card := thread.AskCard{Seq: 3, At: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC), Run: run1, Ask: "ask-1", Kind: "question", Title: "Database", State: "answered"}
	r.svc.WithReader(reader, reader).WithAsks(fakeAskCards{cards: map[domain.PersonaID][]thread.AskCard{"dinesh": {card}}})

	view, err := r.svc.Thread(t.Context(), "dinesh")

	require.NoError(t, err)
	require.Equal(t, []string{thread.ItemPersona, thread.ItemAsk, thread.ItemOwner}, kinds(view.Items))
	require.Equal(t, card, *view.Items[1].Ask)
	require.Equal(t, run1, view.Items[1].Run)

	other, err := r.svc.Thread(t.Context(), "gilfoyle")
	require.NoError(t, err)
	require.NotContains(t, kinds(other.Items), thread.ItemAsk)
}

func TestThread_AsksThatCannotBeReadFailTheThreadInsteadOfShowingItWithoutTheMarker(t *testing.T) {
	r := newRig(t)
	r.svc.WithAsks(fakeAskCards{err: context.DeadlineExceeded})

	_, err := r.svc.Thread(t.Context(), "dinesh")

	require.ErrorIs(t, err, context.DeadlineExceeded)
}
