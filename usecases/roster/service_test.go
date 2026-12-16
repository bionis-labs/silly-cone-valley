package roster_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type fakeRepository struct {
	personas map[domain.PersonaID]domain.Persona
	order    []domain.PersonaID
	events   []domain.Event
	saveErr  error
}

func newFakeRepository(personas ...domain.Persona) *fakeRepository {
	r := &fakeRepository{personas: map[domain.PersonaID]domain.Persona{}}
	for _, p := range personas {
		r.personas[p.ID()] = p
		r.order = append(r.order, p.ID())
	}
	return r
}

func (r *fakeRepository) Snapshot(context.Context) (roster.Snapshot, error) {
	out := make([]domain.Persona, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.personas[id])
	}
	snap := roster.Snapshot{AsOf: uint64(len(r.events)), Everyone: out}
	for _, p := range out {
		if p.Dismissed() {
			snap.Dismissed = append(snap.Dismissed, p)
		} else {
			snap.Personas = append(snap.Personas, p)
		}
	}
	return snap, nil
}

func (r *fakeRepository) Seed(ctx context.Context, personas []domain.Persona, events ...domain.Event) error {
	for _, p := range personas {
		if err := r.Save(ctx, p); err != nil {
			return err
		}
	}
	r.events = append(r.events, events...)
	return nil
}

func (r *fakeRepository) Get(_ context.Context, id domain.PersonaID) (domain.Persona, error) {
	p, ok := r.personas[id]
	if !ok {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	return p, nil
}

func (r *fakeRepository) UpdatePersona(_ context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error) {
	current, ok := r.personas[id]
	if !ok {
		return domain.Persona{}, domain.NotFound("persona", id)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	if r.saveErr != nil {
		return current, r.saveErr
	}
	r.personas[id] = next
	r.events = append(r.events, events...)
	return next, nil
}

func (r *fakeRepository) UpdatePersonas(_ context.Context, ids []domain.PersonaID, change func([]domain.Persona) ([]domain.Persona, []domain.Event, error)) ([]domain.Persona, error) {
	current := make([]domain.Persona, 0, len(ids))
	for _, id := range ids {
		p, ok := r.personas[id]
		if !ok {
			return nil, domain.NotFound("persona", id)
		}
		current = append(current, p)
	}
	next, events, err := change(current)
	if err != nil {
		return current, err
	}
	if r.saveErr != nil {
		return current, r.saveErr
	}
	for _, p := range next {
		if _, ok := r.personas[p.ID()]; !ok {
			r.order = append(r.order, p.ID())
		}
		r.personas[p.ID()] = p
	}
	r.events = append(r.events, events...)
	return next, nil
}

func (r *fakeRepository) Save(_ context.Context, p domain.Persona, events ...domain.Event) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	if _, ok := r.personas[p.ID()]; !ok {
		r.order = append(r.order, p.ID())
	}
	r.personas[p.ID()] = p
	r.events = append(r.events, events...)
	return nil
}

func persona(t *testing.T, id, name string, role domain.Role) domain.Persona {
	t.Helper()
	pid, err := domain.ParsePersonaID(id)
	require.NoError(t, err)
	n, err := domain.ParseName(name)
	require.NoError(t, err)
	return domain.NewPersona(pid, n, role)
}

var fixedNow = time.Date(2026, 11, 25, 9, 30, 0, 0, time.UTC)

func newService(repo roster.Repository) *roster.Service {
	return roster.New(repo, func() time.Time { return fixedNow })
}

func TestBootstrap_SeedsTheCastOnceWithCreatedEvents(t *testing.T) {
	repo := newFakeRepository()
	svc := newService(repo)

	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))

	require.Len(t, repo.personas, 15)
	require.Len(t, repo.events, 15, "fifteen creations, once")
	created, ok := repo.events[0].(domain.PersonaCreated)
	require.True(t, ok)
	require.Equal(t, fixedNow, created.OccurredAt())
}

func TestList_ReturnsPersonasInOrderWithTheSequence(t *testing.T) {
	repo := newFakeRepository(
		persona(t, "erlich", "Erlich", domain.RoleHost),
		persona(t, "richard", "Richard", domain.RoleArchitect),
	)
	repo.events = []domain.Event{domain.PersonaCreated{}, domain.PersonaCreated{}}

	view, err := newService(repo).List(t.Context())

	require.NoError(t, err)
	require.EqualValues(t, 2, view.AsOf)
	require.Equal(t, []roster.PersonaView{
		{ID: "erlich", Name: "Erlich", Role: "host", NotesEnabled: true, NotesMode: "at_once", Runtime: "claude"},
		{ID: "richard", Name: "Richard", Role: "architect", NotesEnabled: true, NotesMode: "at_once", Runtime: "claude"},
	}, view.Personas)
}

func TestRename_SavesThePersonaAndItsEventTogether(t *testing.T) {
	repo := newFakeRepository(persona(t, "richard", "Richard", domain.RoleArchitect))

	view, err := newService(repo).Rename(t.Context(), roster.RenameInput{PersonaID: "richard", Name: " Rich "})

	require.NoError(t, err)
	require.Equal(t, roster.PersonaView{ID: "richard", Name: "Rich", Role: "architect", NotesEnabled: true, NotesMode: "at_once", Runtime: "claude"}, view)
	require.Equal(t, "Rich", repo.personas["richard"].Name().String())
	require.Len(t, repo.events, 1)
	updated, ok := repo.events[0].(domain.PersonaUpdated)
	require.True(t, ok)
	require.Equal(t, fixedNow, updated.OccurredAt())
	require.Equal(t, "Richard", updated.From.String())
}

func TestRename_RejectsInvalidInputWithoutTouchingTheStore(t *testing.T) {
	repo := newFakeRepository(persona(t, "richard", "Richard", domain.RoleArchitect))
	svc := newService(repo)

	tests := []struct {
		name  string
		input roster.RenameInput
	}{
		{"bad id", roster.RenameInput{PersonaID: "Richard!", Name: "Rich"}},
		{"empty name", roster.RenameInput{PersonaID: "richard", Name: "  "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Rename(t.Context(), tt.input)
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
	require.Empty(t, repo.events)
	require.Equal(t, "Richard", repo.personas["richard"].Name().String())
}

func TestRename_UnknownPersonaIsNotFound(t *testing.T) {
	_, err := newService(newFakeRepository()).Rename(t.Context(), roster.RenameInput{PersonaID: "nobody", Name: "Nobody"})

	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestRename_StoreFailureIsReportedAndLeavesNoEvent(t *testing.T) {
	repo := newFakeRepository(persona(t, "richard", "Richard", domain.RoleArchitect))
	repo.saveErr = errors.New("disk full")

	_, err := newService(repo).Rename(t.Context(), roster.RenameInput{PersonaID: "richard", Name: "Rich"})

	require.ErrorContains(t, err, "disk full")
	require.Empty(t, repo.events)
}

type queueingBeforeWrite struct {
	*memory.Store
	t    *testing.T
	once sync.Once
}

func (s *queueingBeforeWrite) queueOnce(ctx context.Context, id domain.PersonaID) {
	s.once.Do(func() {
		message, _ := domain.ParseMessageID("00000000-0000-4000-8000-000000000099")
		prompt, _ := domain.ParsePrompt("queued while the rename was in flight")
		_, err := s.Store.UpdatePersona(ctx, id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			queued, events := p.Enqueue(message, prompt, fixedNow)
			return queued, events, nil
		})
		require.NoError(s.t, err)
	})
}

func (s *queueingBeforeWrite) Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error) {
	p, err := s.Store.Get(ctx, id)
	s.queueOnce(ctx, id)
	return p, err
}

func (s *queueingBeforeWrite) UpdatePersona(ctx context.Context, id domain.PersonaID, change func(domain.Persona) (domain.Persona, []domain.Event, error)) (domain.Persona, error) {
	s.queueOnce(ctx, id)
	return s.Store.UpdatePersona(ctx, id, change)
}

func TestRename_KeepsAMessageQueuedWhileTheRenameWasInFlight(t *testing.T) {
	store := memory.NewStore()
	for _, p := range domain.Cast() {
		require.NoError(t, store.Save(t.Context(), p))
	}

	_, err := newService(&queueingBeforeWrite{Store: store, t: t}).Rename(t.Context(), roster.RenameInput{PersonaID: "richard", Name: "Rich"})

	require.NoError(t, err)
	stored, err := store.Get(t.Context(), "richard")
	require.NoError(t, err)
	require.Equal(t, "Rich", stored.Name().String())
	require.Len(t, stored.Queued(), 1)
}
