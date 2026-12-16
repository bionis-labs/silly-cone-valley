package contract

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func Ledger(t *testing.T, newStore StoreFactory) {
	t.Helper()

	t.Run("an unknown key is not found", func(t *testing.T) {
		_, found, err := newStore(t).Lookup(t.Context(), "k1")
		require.NoError(t, err)
		require.False(t, found)
	})

	t.Run("a recorded result comes back for its key only, bound to its digest", func(t *testing.T) {
		s := newStore(t)
		digest := domain.DigestOf([]byte("task.cancel"))
		require.NoError(t, s.Record(t.Context(), "k1", digest, []byte(`{"ok":true}`)))

		got, found, err := s.Lookup(t.Context(), "k1")
		require.NoError(t, err)
		require.True(t, found)
		require.JSONEq(t, `{"ok":true}`, string(got.Result))
		require.Equal(t, digest, got.Digest)

		_, found, err = s.Lookup(t.Context(), "k2")
		require.NoError(t, err)
		require.False(t, found)
	})

	t.Run("recording a key again replaces its result and its digest", func(t *testing.T) {
		s := newStore(t)
		require.NoError(t, s.Record(t.Context(), "k1", domain.DigestOf([]byte("a")), []byte(`1`)))
		require.NoError(t, s.Record(t.Context(), "k1", domain.DigestOf([]byte("b")), []byte(`2`)))

		got, _, err := s.Lookup(t.Context(), "k1")
		require.NoError(t, err)
		require.Equal(t, "2", string(got.Result))
		require.Equal(t, domain.DigestOf([]byte("b")), got.Digest)
	})
}
