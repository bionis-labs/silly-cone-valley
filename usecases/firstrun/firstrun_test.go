package firstrun_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/firstrun"
)

var at = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)

func newService(t *testing.T) (*firstrun.Service, *memory.Store) {
	t.Helper()
	store := memory.NewStore()
	return firstrun.New(store, func() time.Time { return at }), store
}

func TestState_IsOpenUntilTheOwnerEndsIt(t *testing.T) {
	svc, _ := newService(t)

	got, err := svc.State(t.Context())

	require.NoError(t, err)
	require.Equal(t, firstrun.View{State: "open"}, got)
}

func TestClose_RecordsHowItEndedOnceAndKeepsTheFirstAnswer(t *testing.T) {
	svc, store := newService(t)

	skipped, err := svc.Close(t.Context(), "skipped")
	require.NoError(t, err)
	finished, err := svc.Close(t.Context(), "finished")
	require.NoError(t, err)

	require.Equal(t, firstrun.View{State: "skipped"}, skipped)
	require.Equal(t, firstrun.View{State: "skipped"}, finished)
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, domain.FirstRunClosed{State: domain.FirstRunSkipped, At: at}, entries[0].Event)
}

func TestClose_RefusesAnyOtherWayToEnd(t *testing.T) {
	svc, store := newService(t)

	for _, how := range []string{"", "open", "done"} {
		_, err := svc.Close(t.Context(), how)
		require.ErrorIs(t, err, domain.ErrInvalid, how)
	}

	got, err := svc.State(t.Context())
	require.NoError(t, err)
	require.Equal(t, "open", got.State)
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Empty(t, entries)
}
