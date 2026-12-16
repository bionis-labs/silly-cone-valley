package sqlite_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestStore_ADeskAndItsEventsSurviveAReopenAndTheChainStaysValid(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:3]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	pair := []domain.PersonaID{cast[1].ID(), cast[2].ID()}
	_, err := s.UpdatePersonas(t.Context(), pair, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		a, ea := current[0].SetDesk("fife", at)
		b, eb := current[1].SetDesk("bansuri", at)
		return []domain.Persona{a, b}, append(ea, eb...), nil
	})
	require.NoError(t, err)
	_, err = s.UpdatePersonas(t.Context(), pair, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		a, ea := current[0].SetDesk(current[1].Desk(), at)
		b, eb := current[1].SetDesk(current[0].Desk(), at)
		return []domain.Persona{a, b}, append(ea, eb...), nil
	})
	require.NoError(t, err, "a swap passes the one-desk-one-persona index")
	_, err = s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.SetDesk("", at)
		return next, events, nil
	})
	require.NoError(t, err)

	reopened := open(t, path)
	snap, err := reopened.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.DeskID{"", "", "fife"}, []domain.DeskID{snap.Personas[0].Desk(), snap.Personas[1].Desk(), snap.Personas[2].Desk()})
	entries, err := reopened.After(t.Context(), 3, 20)
	require.NoError(t, err)
	var events []domain.Event
	for _, e := range entries {
		events = append(events, e.Event)
	}
	require.Equal(t, []domain.Event{
		domain.PersonaDeskSet{PersonaID: "richard", To: "fife", At: at},
		domain.PersonaDeskSet{PersonaID: "jared", To: "bansuri", At: at},
		domain.PersonaDeskSet{PersonaID: "richard", From: "fife", To: "bansuri", At: at},
		domain.PersonaDeskSet{PersonaID: "jared", From: "bansuri", To: "fife", At: at},
		domain.PersonaDeskSet{PersonaID: "richard", From: "bansuri", At: at},
	}, events)
	require.NoError(t, reopened.VerifyChain(t.Context()))
}

func TestStore_TheDatabaseItselfRefusesTwoPersonasOnOneDesk(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:3]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	a, _ := cast[1].SetDesk("fife", at)
	require.NoError(t, s.Save(t.Context(), a))
	b, _ := cast[2].SetDesk("fife", at)

	err := s.Save(t.Context(), b)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestStore_ADeskIdThisBinaryDoesNotKnowNeverStopsTheEngineOrTheStream(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:3]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	_, err := s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.SetDesk("tinfoil-booth", at)
		return next, events, nil
	})
	require.NoError(t, err)
	_, err = rawDB(t, path).ExecContext(t.Context(), `UPDATE personas SET desk = 'capn-table' WHERE id = 'jared'`)
	require.NoError(t, err)

	reopened := open(t, path)
	snap, err := reopened.Snapshot(t.Context())
	got, getErr := reopened.Get(t.Context(), "jared")
	entries, afterErr := reopened.After(t.Context(), 0, 20)
	bootstrap := roster.New(reopened, func() time.Time { return at }).Bootstrap(t.Context(), roster.TeamHost)

	require.NoError(t, err)
	require.NoError(t, getErr)
	require.NoError(t, afterErr)
	require.NoError(t, bootstrap)
	require.Equal(t, domain.DeskID("capn-table"), got.Desk())
	require.Equal(t, domain.DeskID("tinfoil-booth"), snap.Personas[1].Desk())
	require.Equal(t, domain.PersonaDeskSet{PersonaID: "richard", To: "tinfoil-booth", At: at}, entries[len(entries)-1].Event)
	seats := domain.AssignDesks(snap.Personas)
	require.Equal(t, domain.DeskID("stealth-garage-2-1"), seats["richard"], "seated automatically, at his own desk")
	require.Equal(t, domain.DeskID("stealth-garage-1-2"), seats["jared"], "seated at his own desk, as if he had none")
	require.NoError(t, reopened.VerifyChain(t.Context()))
}

func TestStore_ATombstoneWithAStoredDeskReadsBackWithNone(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:2]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	gone, events := cast[1].GoHome(at)
	require.NoError(t, s.Save(t.Context(), gone, events...))
	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE personas SET desk = 'fife' WHERE id = 'richard'`)
	require.NoError(t, err)

	got, err := open(t, path).Get(t.Context(), "richard")

	require.NoError(t, err)
	require.True(t, got.Dismissed())
	require.Equal(t, domain.DeskID(""), got.Desk())
}

func TestStore_ADismissedRowThatHoldsADeskDoesNotBlockAnotherPersonaFromTakingIt(t *testing.T) {
	path := newPath(t)
	s := open(t, path)
	cast := domain.Cast()[:3]
	for _, p := range cast {
		require.NoError(t, s.Save(t.Context(), p, p.Created(at)))
	}
	gone, events := cast[1].GoHome(at)
	require.NoError(t, s.Save(t.Context(), gone, events...))
	_, err := rawDB(t, path).ExecContext(t.Context(), `UPDATE personas SET desk = 'fife' WHERE id = 'richard'`)
	require.NoError(t, err)

	_, err = s.UpdatePersona(t.Context(), "jared", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, moved := p.SetDesk("fife", at)
		return next, moved, nil
	})

	require.NoError(t, err)
	got, err := s.Get(t.Context(), "jared")
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("fife"), got.Desk())
}
