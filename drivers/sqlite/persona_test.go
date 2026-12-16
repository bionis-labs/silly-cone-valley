package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestStore_APersonaCreatedEventWrittenBeforeBriefsExistedReplaysWithNoBrief(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	host := domain.Cast()[0]
	require.NoError(t, s.Save(t.Context(), host, host.Created(at)))
	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE events SET payload = json_remove(payload, '$.brief') WHERE type = 'persona.created'`)
	require.NoError(t, err)

	entries, err := s.After(t.Context(), 0, 10)

	require.NoError(t, err)
	created, ok := entries[0].Event.(domain.PersonaCreated)
	require.True(t, ok)
	require.Empty(t, created.Brief.String())
}

func TestStore_ALookSetEventAndRowSurviveAReopen(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	name, err := domain.ParseName("Celeste")
	require.NoError(t, err)
	added, created, err := domain.AddPersona(domain.Cast()[:1], nil, "celeste", name, domain.RolePM, domain.PersonaBrief{}, at)
	require.NoError(t, err)
	look, err := domain.ParseLook(domain.LookParts{Skin: "#F0D6C2", Hair: "#8fb4d9", Style: "long", Shirt: "#eef1f8", Accessories: []string{"headset"}})
	require.NoError(t, err)
	styled, events, err := added.SetLook(look, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), added, created...))
	require.NoError(t, s.Save(t.Context(), styled, events...))

	reopened := open(t, path)
	got, err := reopened.Get(t.Context(), "celeste")
	require.NoError(t, err)
	require.Equal(t, "#f0d6c2", got.Look().Parts().Skin)
	require.Equal(t, []string{"headset"}, got.Look().Parts().Accessories)
	entries, err := reopened.After(t.Context(), 0, 10)
	require.NoError(t, err)
	set, ok := entries[len(entries)-1].Event.(domain.PersonaLookSet)
	require.True(t, ok)
	require.True(t, set.Look.Equal(look))
	require.NoError(t, reopened.VerifyChain(t.Context()))
}

func TestStore_ALookEventWhosePiecesThisBuildDoesNotKnowStillReplays(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	name, err := domain.ParseName("Celeste")
	require.NoError(t, err)
	added, created, err := domain.AddPersona(domain.Cast()[:1], nil, "celeste", name, domain.RolePM, domain.PersonaBrief{}, at)
	require.NoError(t, err)
	look, err := domain.ParseLook(domain.LookParts{Skin: "#f0d6c2", Hair: "#8fb4d9", Style: "long", Shirt: "#eef1f8"})
	require.NoError(t, err)
	styled, events, err := added.SetLook(look, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), added, created...))
	require.NoError(t, s.Save(t.Context(), styled, events...))
	db := rawDB(t, path)
	_, err = db.ExecContext(t.Context(), `UPDATE events SET payload = json_set(payload, '$.look.outfit', 'tuxedo', '$.look.acc', json('["halo"]')) WHERE type = 'persona.look_set'`)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE personas SET look = json_set(look, '$.outfit', 'tuxedo', '$.acc', json('["halo"]')) WHERE id = 'celeste'`)
	require.NoError(t, err)

	reopened := open(t, path)
	entries, err := reopened.After(t.Context(), 0, 10)
	require.NoError(t, err)
	set, ok := entries[len(entries)-1].Event.(domain.PersonaLookSet)
	require.True(t, ok)
	require.Equal(t, "tuxedo", set.Look.Parts().Outfit)
	got, err := reopened.Get(t.Context(), "celeste")
	require.NoError(t, err)
	require.Equal(t, []string{"halo"}, got.Look().Parts().Accessories)
	snap, err := reopened.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, snap.Personas, 1)
}

func TestStore_ASwapThatFailsOnTheSecondPersonaChangesNeitherAndWritesNoEvent(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	team := domain.Cast()
	host := team[0]
	name, err := domain.ParseName("Celeste")
	require.NoError(t, err)
	added, events, err := domain.AddPersona(team[:1], nil, "celeste", name, domain.RolePM, domain.PersonaBrief{}, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), host, host.Created(at)))
	require.NoError(t, s.Save(t.Context(), added, events...))
	_, err = rawDB(t, path).ExecContext(t.Context(), `CREATE TRIGGER no_host_update BEFORE UPDATE ON personas WHEN NEW.id = 'erlich' BEGIN SELECT RAISE(ABORT, 'boom'); END`)
	require.NoError(t, err)
	before, err := s.Snapshot(t.Context())
	require.NoError(t, err)

	_, err = s.UpdatePersonas(t.Context(), []domain.PersonaID{"celeste", "erlich"}, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		swap, err := domain.SwapHost(current, "celeste", domain.RolePM, at)
		return []domain.Persona{swap.NewHost, swap.OldHost}, swap.Events, err
	})

	require.Error(t, err)
	after, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_TheSetupSwitchAndItsEventSurviveAReopen(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	gilfoyle := domain.Cast()[8]
	require.NoError(t, s.Save(t.Context(), gilfoyle, gilfoyle.Created(at)))
	on, events, err := gilfoyle.SetOwnSetup(true, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), on, events...))

	got, err := open(t, path).Get(t.Context(), "gilfoyle")
	require.NoError(t, err)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)

	require.True(t, got.OwnSetup())
	require.Equal(t, domain.PersonaSetupSet{PersonaID: "gilfoyle", OwnSetup: true, At: at}, entries[len(entries)-1].Event)
}
