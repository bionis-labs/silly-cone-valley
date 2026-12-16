package roster_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestDefaultRuntime_SeedsTheTeamAndStampsAddedAndHiredPeople(t *testing.T) {
	store := memory.NewStore()
	svc := newService(store).WithDefaultRuntime(func() domain.RuntimeKind { return domain.RuntimeCodex })
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamHost))
	added, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	hired, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "richard"})
	require.NoError(t, err)

	list, err := svc.List(t.Context())
	require.NoError(t, err)
	for _, p := range list.Personas {
		require.Equal(t, "codex", p.Runtime, p.ID)
	}
	require.Equal(t, "codex", added.Runtime)
	require.Equal(t, "codex", hired.Runtime)
}

func TestDefaultRuntime_ClaudeWritesNoExtraEvent(t *testing.T) {
	svc, store, _ := teamService(t)

	entries, err := store.After(t.Context(), 0, 200)
	require.NoError(t, err)
	for _, entry := range entries {
		require.NotEqual(t, "persona.runtime_set", entry.Event.EventName())
	}
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, "claude", list.Personas[0].Runtime)
}

func TestSetRuntimeAll_MovesEveryoneOnTheFloorAndSentHomeAndCountsOnlyTheChanged(t *testing.T) {
	svc, _, _ := teamService(t)
	_, err := svc.SetRuntime(t.Context(), "celeste", "codex")
	require.NoError(t, err)

	moved, err := svc.SetRuntimeAll(t.Context(), "codex")
	require.NoError(t, err)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, len(list.Personas)-1, moved, "celeste was already on codex")
	for _, p := range list.Personas {
		require.Equal(t, "codex", p.Runtime, p.ID)
	}
	again, err := svc.SetRuntimeAll(t.Context(), "codex")
	require.NoError(t, err)
	require.Zero(t, again)
	_, err = svc.SetRuntimeAll(t.Context(), "gemini")
	require.Error(t, err)
}
