package bridges

import (
	"strings"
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

func saidIn(t *testing.T, b *Bridges, runID string) string {
	t.Helper()
	detail, err := b.Run.Detail(t.Context(), runID, 0, 1000)
	require.NoError(t, err)
	var all strings.Builder
	for _, e := range detail.Events {
		if message, ok := e.Event.(domain.RunMessage); ok {
			all.WriteString(message.Text + "\n")
		}
	}
	return all.String()
}

func TestRoleChange_TheHostReadsTheNewRoleInTheSameConversationOnTheNextMessage(t *testing.T) {
	b := envRecordingBridgesOn(t, memory.NewStore())
	before, err := b.Thread.Send(t.Context(), "erlich", "hello")
	require.NoError(t, err)
	awaitIdle(t, b, before.RunID)
	require.Contains(t, saidIn(t, b, before.RunID), "- Richard, architect: free")

	changed, err := b.Roster.SetRole(t.Context(), "richard", "builder")
	require.NoError(t, err)
	require.Equal(t, "builder", changed.Role)
	after, err := b.Thread.Send(t.Context(), "erlich", "who can build this?")
	require.NoError(t, err)
	awaitIdle(t, b, after.RunID)

	require.NotEqual(t, before.RunID, after.RunID)
	told := saidIn(t, b, after.RunID)
	require.Contains(t, told, "- Richard, builder: free")
	require.NotContains(t, told, "Richard, architect")
	old, err := b.Run.Detail(t.Context(), before.RunID, 0, 1)
	require.NoError(t, err)
	require.Equal(t, "ended", old.Run.State)
	fresh, err := b.Run.Detail(t.Context(), after.RunID, 0, 1)
	require.NoError(t, err)
	require.True(t, fresh.Run.Resumes, "the conversation goes on")
	require.Equal(t, old.Run.Session, fresh.Run.Session)
}
