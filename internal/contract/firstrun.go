package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func FirstRun(t *testing.T, newStore StoreFactory) {
	t.Helper()

	t.Run("a new store has not closed the first run", func(t *testing.T) {
		got, err := newStore(t).FirstRun(t.Context())

		require.NoError(t, err)
		require.False(t, got.Closed())
		require.Equal(t, domain.FirstRunOpen, got.State())
	})

	t.Run("a closed first run comes back as it was closed, with its one event", func(t *testing.T) {
		s := newStore(t)
		closed, events := domain.FirstRun{}.Close(domain.FirstRunFinished, at)
		require.NoError(t, s.SaveFirstRun(t.Context(), closed, events...))

		got, err := s.FirstRun(t.Context())

		require.NoError(t, err)
		require.Equal(t, domain.FirstRunFinished, got.State())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Equal(t, []feed.Entry{{Seq: 1, Event: domain.FirstRunClosed{State: domain.FirstRunFinished, At: at}}}, entries)
	})

	t.Run("a second close changes nothing and records nothing", func(t *testing.T) {
		s := newStore(t)
		first, firstEvents := domain.FirstRun{}.Close(domain.FirstRunSkipped, at)
		require.NoError(t, s.SaveFirstRun(t.Context(), first, firstEvents...))
		second, secondEvents := domain.FirstRun{}.Close(domain.FirstRunFinished, at)
		require.NoError(t, s.SaveFirstRun(t.Context(), second, secondEvents...))

		got, err := s.FirstRun(t.Context())

		require.NoError(t, err)
		require.Equal(t, domain.FirstRunSkipped, got.State())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})

	t.Run("an open first run is refused and nothing is recorded", func(t *testing.T) {
		s := newStore(t)

		err := s.SaveFirstRun(t.Context(), domain.FirstRun{}, domain.FirstRunClosed{State: domain.FirstRunOpen, At: at})

		require.ErrorIs(t, err, domain.ErrInvalid)
		got, readErr := s.FirstRun(t.Context())
		require.NoError(t, readErr)
		require.False(t, got.Closed())
		entries, afterErr := s.After(t.Context(), 0, 10)
		require.NoError(t, afterErr)
		require.Empty(t, entries)
	})
}
