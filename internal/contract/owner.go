package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func Owner(t *testing.T, newStore StoreFactory) {
	t.Helper()

	t.Run("a new store has the owner in the plain look", func(t *testing.T) {
		got, err := newStore(t).Owner(t.Context())

		require.NoError(t, err)
		require.True(t, got.Look().IsZero())
	})

	t.Run("the owner's look comes back as it was set, with its event", func(t *testing.T) {
		s := newStore(t)
		look := sampleLook(t)
		dressed, events := domain.Owner{}.ChangeLook(look, at)
		require.NoError(t, s.SaveOwner(t.Context(), dressed, events...))

		got, err := s.Owner(t.Context())

		require.NoError(t, err)
		require.True(t, got.Look().Equal(look))
		require.Equal(t, look.Parts(), got.Look().Parts())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Equal(t, []feed.Entry{{Seq: 1, Event: domain.OwnerLookSet{Look: look, At: at}}}, entries)
	})

	t.Run("a later look replaces the first and the plain look clears it", func(t *testing.T) {
		s := newStore(t)
		first, events := domain.Owner{}.ChangeLook(sampleLook(t), at)
		require.NoError(t, s.SaveOwner(t.Context(), first, events...))
		other, err := domain.ParseLook(domain.LookParts{Skin: "#e8c9ae", Hair: "#2a1f1a", Style: "spiky", Shirt: "#1c1a1e"})
		require.NoError(t, err)
		second, events := first.ChangeLook(other, at)
		require.NoError(t, s.SaveOwner(t.Context(), second, events...))

		got, err := s.Owner(t.Context())
		require.NoError(t, err)
		require.True(t, got.Look().Equal(other))

		plain, events := second.ChangeLook(domain.Look{}, at)
		require.NoError(t, s.SaveOwner(t.Context(), plain, events...))
		got, err = s.Owner(t.Context())
		require.NoError(t, err)
		require.True(t, got.Look().IsZero())
		entries, err := s.After(t.Context(), 0, 10)
		require.NoError(t, err)
		require.Len(t, entries, 3)
		require.Equal(t, domain.OwnerLookSet{At: at}, entries[2].Event)
	})
}
