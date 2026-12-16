package roster_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSetModel_StoresTheTierForAnyPersonaWritesOneEventAndNullClearsIt(t *testing.T) {
	svc, store, _ := teamService(t)

	deep, err := svc.SetModel(t.Context(), "celeste", new("deep"), nil)
	require.NoError(t, err)
	require.Equal(t, "deep", deep.ModelTier)
	_, err = svc.SetModel(t.Context(), "celeste", new("deep"), nil)
	require.NoError(t, err)
	pack, err := svc.SetModel(t.Context(), "richard", new("fast"), nil)
	require.NoError(t, err)
	require.Equal(t, "fast", pack.ModelTier, "a persona of the show's cast has a tier too")
	host, err := svc.SetModel(t.Context(), "erlich", new("fast"), nil)
	require.NoError(t, err)
	require.Equal(t, "fast", host.ModelTier, "the engine has no minimum model, so the host may choose any tier")
	cleared, err := svc.SetModel(t.Context(), "celeste", nil, nil)
	require.NoError(t, err)

	require.Equal(t, "", cleared.ModelTier)
	entries, err := store.After(t.Context(), 15, 20)
	require.NoError(t, err)
	require.Len(t, entries, 5, "creation, deep, richard, erlich and the clearing: the repeat wrote nothing")
	require.Equal(t, domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierDeep, At: entries[4].Event.OccurredAt()}, entries[4].Event)
}

func TestSetModel_ANamedModelTakesThePlaceOfTheTierAndNullClearsBoth(t *testing.T) {
	svc, store, _ := teamService(t)

	_, err := svc.SetModel(t.Context(), "celeste", new("deep"), nil)
	require.NoError(t, err)
	named, err := svc.SetModel(t.Context(), "celeste", nil, new("claude-haiku-4-5"))
	require.NoError(t, err)
	require.Equal(t, "claude-haiku-4-5", named.ModelName)
	require.Equal(t, "", named.ModelTier, "a named model replaces the tier")
	tiered, err := svc.SetModel(t.Context(), "celeste", new("fast"), nil)
	require.NoError(t, err)
	require.Equal(t, "fast", tiered.ModelTier)
	require.Equal(t, "", tiered.ModelName, "and a tier replaces the named model")
	cleared, err := svc.SetModel(t.Context(), "celeste", nil, nil)
	require.NoError(t, err)
	require.Equal(t, "", cleared.ModelTier+cleared.ModelName)

	entries, err := store.After(t.Context(), 15, 20)
	require.NoError(t, err)
	require.Len(t, entries, 5)
	require.Equal(t, domain.PersonaModelSet{PersonaID: "celeste", From: domain.ModelTierDeep, Name: domain.RestoreModelName("claude-haiku-4-5"), At: entries[2].Event.OccurredAt()}, entries[2].Event)
	require.Equal(t, domain.PersonaModelSet{PersonaID: "celeste", To: domain.ModelTierFast, FromName: domain.RestoreModelName("claude-haiku-4-5"), At: entries[3].Event.OccurredAt()}, entries[3].Event, "leaving a named model logs the name it left")

	again, err := svc.SetModel(t.Context(), "celeste", nil, new("claude-haiku-4-5"))
	require.NoError(t, err)
	require.Equal(t, "claude-haiku-4-5", again.ModelName)
	_, err = svc.SetModel(t.Context(), "celeste", nil, nil)
	require.NoError(t, err)
	last, err := store.After(t.Context(), entries[len(entries)-1].Seq, 20)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaModelSet{PersonaID: "celeste", FromName: domain.RestoreModelName("claude-haiku-4-5"), At: last[1].Event.OccurredAt()}, last[1].Event, "a named model back to Follow the role is logged as what it was")
}

func TestSetModel_RefusesANameOutsideTheClosedShapeAndATierWithAName(t *testing.T) {
	svc, store, _ := teamService(t)

	for _, bad := range []string{"", "-p", "--dangerously-skip-permissions", ".hidden", "opus 4", "opus\n", "haiku;rm", "a/b", "$(x)", "é", strings.Repeat("a", 65)} {
		_, err := svc.SetModel(t.Context(), "celeste", nil, &bad)
		require.ErrorIs(t, err, domain.ErrInvalid, "%q", bad)
	}
	_, both := svc.SetModel(t.Context(), "celeste", new("fast"), new("haiku"))
	require.ErrorIs(t, both, domain.ErrInvalid)
	for _, good := range []string{"haiku", "claude-sonnet-4-5-20250929", "opus[1m]", "us.anthropic.claude-opus-4_1", strings.Repeat("a", 64)} {
		_, err := svc.SetModel(t.Context(), "celeste", nil, &good)
		require.NoError(t, err, good)
	}
	entries, err := store.After(t.Context(), 15, 20)
	require.NoError(t, err)
	require.Len(t, entries, 6, "the creation and the five accepted names")
}

func TestSetModel_RefusesAnUnknownTierAndAnUnknownPersona(t *testing.T) {
	svc, store, _ := teamService(t)

	for _, bad := range []string{"", "default", "Deep", "opus"} {
		_, err := svc.SetModel(t.Context(), "celeste", &bad, nil)
		require.ErrorIs(t, err, domain.ErrInvalid, "%q", bad)
	}
	_, unknown := svc.SetModel(t.Context(), "nobody", new("fast"), nil)
	_, badID := svc.SetModel(t.Context(), "Bad Id", new("fast"), nil)

	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.ErrorIs(t, badID, domain.ErrInvalid)
	entries, err := store.After(t.Context(), 15, 20)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the creation: nothing refused was written")
}

func TestSetNotes_SwitchesNotesOffAndOnWithOneEventEach(t *testing.T) {
	svc, store, _ := teamService(t)

	off, err := svc.SetNotes(t.Context(), "richard", new(false), nil)
	require.NoError(t, err)
	require.False(t, off.NotesEnabled)
	_, err = svc.SetNotes(t.Context(), "richard", new(false), nil)
	require.NoError(t, err)
	on, err := svc.SetNotes(t.Context(), "richard", new(true), nil)
	require.NoError(t, err)
	require.True(t, on.NotesEnabled)

	entries, err := store.After(t.Context(), 15, 20)
	require.NoError(t, err)
	require.Len(t, entries, 3, "creation, off, on")
	require.IsType(t, domain.PersonaMemorySet{}, entries[1].Event)
	_, unknown := svc.SetNotes(t.Context(), "nobody", new(false), nil)
	require.ErrorIs(t, unknown, domain.ErrNotFound)
}
