package bridges_test

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/bridges"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func game(id string, players ...string) alwaysblue.GameInput {
	return alwaysblue.GameInput{ID: id, Players: players, Catches: []domain.CatchInput{
		{Persona: players[0], Colour: "blue"}, {Persona: players[1], Colour: "yellow"},
	}}
}

func TestNew_TheBoardKnowsOnlyWhoIsOnTheRoster(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	b, err := bridges.New(t.Context(), teamOf(t, root), logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)

	recorded, err := b.AlwaysBlue.Record(t.Context(), game("g1", "erlich", "celeste"))
	require.NoError(t, err)
	require.True(t, recorded)
	_, err = b.AlwaysBlue.Record(t.Context(), game("g2", "erlich", "stranger"))

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.ErrorContains(t, err, "stranger is not on the floor")
	board, err := b.AlwaysBlue.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, 1, board.Games())
}

func TestNew_APersonaSentHomeStillCountsOnTheBoard(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	b, err := bridges.New(t.Context(), teamOf(t, root), logger, bridges.WithStore(memory.NewStore()))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = b.Roster.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})
	require.NoError(t, err)

	recorded, err := b.AlwaysBlue.Record(t.Context(), game("g1", "erlich", "celeste"))
	require.NoError(t, err)
	require.True(t, recorded)
}

func TestNew_TheBoardLivesInOnePlainFileInTheAppFolderAndNotInTheEventLog(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	cfg := teamOf(t, root)
	store := memory.NewStore()
	b, err := bridges.New(t.Context(), cfg, logger, bridges.WithStore(store))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	before, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)

	_, err = b.Roster.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	before, err = store.After(t.Context(), 0, 1000)
	require.NoError(t, err)

	_, err = b.AlwaysBlue.Record(t.Context(), game("g1", "erlich", "celeste"))
	require.NoError(t, err)

	info, err := os.Stat(cfg.AlwaysBluePath())
	require.NoError(t, err)
	require.Equal(t, filepath.Join(root, "always-blue.json"), cfg.AlwaysBluePath())
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	after, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	require.Len(t, after, len(before))
	require.Same(t, b.AlwaysBlue, b.HTTPOptions(fstest.MapFS{}, "t", logger).AlwaysBlue)
}
