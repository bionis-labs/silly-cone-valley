package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestFirstRun_StartsOpenAndTheFirstCloseWins(t *testing.T) {
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	open := domain.FirstRun{}
	require.Equal(t, domain.FirstRunOpen, open.State())
	require.False(t, open.Closed())

	skipped, events := open.Close(domain.FirstRunSkipped, at)
	require.Equal(t, domain.FirstRunSkipped, skipped.State())
	require.True(t, skipped.Closed())
	require.Equal(t, []domain.Event{domain.FirstRunClosed{State: domain.FirstRunSkipped, At: at}}, events)

	again, none := skipped.Close(domain.FirstRunFinished, at)
	require.Equal(t, domain.FirstRunSkipped, again.State())
	require.Empty(t, none)
}

func TestParseFirstRunEnd_AcceptsOnlyTheTwoWaysToEnd(t *testing.T) {
	for _, ok := range []string{"finished", "skipped"} {
		got, err := domain.ParseFirstRunEnd(ok)
		require.NoError(t, err)
		require.Equal(t, domain.FirstRunState(ok), got)
	}
	for _, bad := range []string{"", "open", "Finished", "done", " skipped"} {
		_, err := domain.ParseFirstRunEnd(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestRestoreFirstRun_ReadsWhatTheStoreKept(t *testing.T) {
	for stored, want := range map[string]domain.FirstRunState{"": domain.FirstRunOpen, "open": domain.FirstRunOpen, "finished": domain.FirstRunFinished, "skipped": domain.FirstRunSkipped} {
		got, err := domain.RestoreFirstRun(stored)
		require.NoError(t, err)
		require.Equal(t, want, got.State(), stored)
		require.Equal(t, want != domain.FirstRunOpen, got.Closed(), stored)
	}
	_, err := domain.RestoreFirstRun("lost")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestFirstRunClosed_NamesItself(t *testing.T) {
	require.Equal(t, "firstrun.closed", domain.FirstRunClosed{}.EventName())
}
