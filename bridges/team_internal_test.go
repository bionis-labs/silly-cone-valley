package bridges

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
)

func TestTeamCounts_CountsThePersonasOnTheFloorByRole(t *testing.T) {
	store := memory.NewStore()
	cast := domain.Cast()
	require.NoError(t, store.Seed(t.Context(), cast))
	want := map[domain.Role]int{}
	for _, p := range cast {
		want[p.Role()]++
	}

	got, err := teamCounts{store}.Counts(t.Context())

	require.NoError(t, err)
	require.Equal(t, want, got)
	require.Positive(t, got[domain.RoleBuilder])
}

func TestTeamBoard_ListsEveryoneButTheHostAsFreeWhenNothingIsRunning(t *testing.T) {
	store := memory.NewStore()
	require.NoError(t, store.Seed(t.Context(), domain.Cast()))

	text, err := teamBoard{store: store}.Section(t.Context(), "run-1")

	require.NoError(t, err)
	require.Contains(t, text, "===== TEAM run-1 BEGIN =====")
	require.Contains(t, text, "- Dinesh, builder: free")
	require.NotContains(t, text, "Erlich")
}

func TestTeamBoard_ForHostIsEmptyForEveryoneElse(t *testing.T) {
	store := memory.NewStore()
	require.NoError(t, store.Seed(t.Context(), domain.Cast()))

	other, err := teamBoard{store: store}.ForHost(t.Context(), "dinesh", "run-1")
	require.NoError(t, err)
	host, err := teamBoard{store: store}.ForHost(t.Context(), "erlich", "run-1")
	require.NoError(t, err)

	require.Empty(t, other)
	require.Contains(t, host, "===== TEAM run-1 BEGIN =====")
}
