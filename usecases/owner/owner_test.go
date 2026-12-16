package owner_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/owner"
)

var at = time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)

func newService(t *testing.T) (*owner.Service, *memory.Store) {
	t.Helper()
	store := memory.NewStore()
	return owner.New(store, func() time.Time { return at }), store
}

func mine() *domain.LookParts {
	return &domain.LookParts{Skin: "#E8C9AE", Hair: "#2a1f1a", Style: "spiky", Shirt: "#1c1a1e", Outfit: "hoodie", Accessories: []string{"stubble", "headphones"}}
}

func TestChangeLook_KeepsTheOwnersLookAndRecordsOneEventPerChange(t *testing.T) {
	svc, store := newService(t)

	first, err := svc.ChangeLook(t.Context(), mine())
	require.NoError(t, err)
	again, err := svc.ChangeLook(t.Context(), mine())
	require.NoError(t, err)

	require.Equal(t, "#e8c9ae", first.Parts().Skin)
	require.Equal(t, []string{"stubble", "headphones"}, first.Parts().Accessories)
	require.True(t, again.Equal(first))
	read, err := svc.Look(t.Context())
	require.NoError(t, err)
	require.True(t, read.Equal(first))
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1, "the same look again records nothing")
	require.Equal(t, domain.OwnerLookSet{Look: first, At: at}, entries[0].Event)
}

func TestChangeLook_NilGoesBackToThePlainLook(t *testing.T) {
	svc, store := newService(t)
	_, err := svc.ChangeLook(t.Context(), mine())
	require.NoError(t, err)

	cleared, err := svc.ChangeLook(t.Context(), nil)

	require.NoError(t, err)
	require.True(t, cleared.IsZero())
	read, err := svc.Look(t.Context())
	require.NoError(t, err)
	require.True(t, read.IsZero())
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, domain.OwnerLookSet{At: at}, entries[1].Event)
}

func TestChangeLook_RefusesAPieceTheFigureDoesNotHaveAndKeepsTheLook(t *testing.T) {
	svc, store := newService(t)
	kept, err := svc.ChangeLook(t.Context(), mine())
	require.NoError(t, err)
	bad := mine()
	bad.Style = "tophat"

	_, err = svc.ChangeLook(t.Context(), bad)

	require.ErrorIs(t, err, domain.ErrInvalid)
	read, err := svc.Look(t.Context())
	require.NoError(t, err)
	require.True(t, read.Equal(kept))
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
