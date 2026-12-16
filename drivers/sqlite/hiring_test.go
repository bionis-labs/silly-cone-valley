package sqlite_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func goHome(personas []domain.Persona) ([]domain.Persona, []domain.Event) {
	var gone []domain.Persona
	var events []domain.Event
	for _, p := range personas {
		next, more := p.GoHome(at)
		gone, events = append(gone, next), append(events, more...)
	}
	return gone, events
}

func TestStore_TombstonesSurviveAReopenAndTheEventsReplay(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:3]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	ids := []domain.PersonaID{cast[1].ID(), cast[2].ID()}
	_, err := s.UpdatePersonas(t.Context(), ids, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		gone, events := goHome(rows)
		return gone, events, nil
	})
	require.NoError(t, err)

	reopened := open(t, path)
	snap, err := reopened.Snapshot(t.Context())

	require.NoError(t, err)
	require.Len(t, snap.Personas, 1)
	require.Len(t, snap.Dismissed, 2)
	require.Equal(t, at, snap.Dismissed[0].DismissedAt())
	entries, err := reopened.After(t.Context(), 3, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, domain.PersonaDismissed{PersonaID: "richard", At: at}, entries[0].Event)
	require.NoError(t, reopened.VerifyChain(t.Context()))
}

func TestStore_AnUpdateOfSeveralPersonasThatFailsMidwayDismissesNobody(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:4]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	_, err := rawDB(t, path).ExecContext(t.Context(), `CREATE TRIGGER no_last BEFORE INSERT ON events WHEN NEW.type = 'persona.dismissed' AND NEW.payload LIKE '%`+cast[3].ID().String()+`%' BEGIN SELECT RAISE(ABORT, 'crash'); END`)
	require.NoError(t, err)
	before, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	ids := []domain.PersonaID{cast[1].ID(), cast[2].ID(), cast[3].ID()}
	leave := func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		gone, events := goHome(rows)
		return gone, events, nil
	}

	_, err = s.UpdatePersonas(t.Context(), ids, leave)

	require.Error(t, err)
	after, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, before, after, "no dismissal and no event stayed behind")

	_, err = rawDB(t, path).ExecContext(t.Context(), `DROP TRIGGER no_last`)
	require.NoError(t, err)
	_, err = s.UpdatePersonas(t.Context(), ids, leave)
	require.NoError(t, err)
	done, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, done.Dismissed, 3, "the next try sends all three home at once")
	require.NoError(t, s.VerifyChain(t.Context()))
}

func TestStore_ASeedThatFailsRollsBackEveryPersona(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	seed := domain.Cast()[:2]
	_, err := rawDB(t, path).ExecContext(t.Context(), `CREATE TRIGGER no_second BEFORE INSERT ON events WHEN NEW.type = 'persona.created' AND NEW.payload LIKE '%`+seed[1].ID().String()+`%' BEGIN SELECT RAISE(ABORT, 'crash'); END`)
	require.NoError(t, err)

	err = s.Seed(t.Context(), seed, seed[0].Created(at), seed[1].Created(at))

	require.Error(t, err)
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Empty(t, snap.Personas, "an empty roster stays empty, so the next start seeds again")
	require.Zero(t, snap.AsOf)
}
