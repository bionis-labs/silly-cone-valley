package contract

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func Roster(t *testing.T, newStore StoreFactory) {
	t.Helper()

	t.Run("an empty store has no personas and sequence zero", func(t *testing.T) {
		snap, err := newStore(t).Snapshot(t.Context())
		require.NoError(t, err)
		require.Empty(t, snap.Personas)
		require.Zero(t, snap.AsOf)
	})

	t.Run("saving a persona with an event lists it and advances the sequence", func(t *testing.T) {
		s := newStore(t)
		seed := team(t, 2)
		create(t, s, seed[0])
		create(t, s, seed[1])

		snap, err := s.Snapshot(t.Context())

		require.NoError(t, err)
		require.Equal(t, seed, snap.Personas)
		require.EqualValues(t, 2, snap.AsOf)
	})

	t.Run("gets a persona by id", func(t *testing.T) {
		s := newStore(t)
		seed := team(t, 2)
		create(t, s, seed[0])
		create(t, s, seed[1])

		got, err := s.Get(t.Context(), seed[1].ID())

		require.NoError(t, err)
		require.Equal(t, seed[1], got)
	})

	t.Run("an unknown id is not found", func(t *testing.T) {
		_, err := newStore(t).Get(t.Context(), "nobody")
		require.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("saving again replaces the persona and keeps its place", func(t *testing.T) {
		s := newStore(t)
		seed := team(t, 3)
		for _, p := range seed {
			create(t, s, p)
		}

		renamed := rename(t, s, seed[1], "Rich")

		snap, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Equal(t, []domain.Persona{seed[0], renamed, seed[2]}, snap.Personas)
		require.EqualValues(t, 4, snap.AsOf)
	})

	t.Run("a conversation that started and ended is kept and cleared with the persona", func(t *testing.T) { conversationRoundTrip(t, newStore(t)) })
	t.Run("goal suggestions wait on the host until the owner answers them", func(t *testing.T) { suggestionRoundTrip(t, newStore(t)) })
	t.Run("a queue of messages is kept in order and emptied as they are delivered", func(t *testing.T) { queueRoundTrip(t, newStore(t)) })

	t.Run("updating a persona applies the change and its events together or not at all", func(t *testing.T) { updatePersona(t, newStore(t)) })
	keptChoiceCases(t, newStore)
	lookCases(t, newStore)
	deskDressCases(t, newStore)
	updatingSeveral(t, newStore)

	t.Run("sending personas home", func(t *testing.T) { sendingHome(t, newStore) })
	t.Run("a pending send-home and a pending host swap are kept with the persona until they are dropped or applied", func(t *testing.T) { pendingRoundTrip(t, newStore(t)) })
	t.Run("a persona keeps the desk it was given, two never share one, and a swap exchanges two in one update", func(t *testing.T) { deskRoundTrip(t, newStore) })
	t.Run("saving without events leaves the sequence alone", func(t *testing.T) {
		s := newStore(t)
		seed := team(t, 1)

		require.NoError(t, s.Save(t.Context(), seed[0]))

		snap, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Equal(t, seed, snap.Personas)
		require.Zero(t, snap.AsOf)
	})
}

func conversationRoundTrip(t *testing.T, s Store) {
	seed := team(t, 2)
	create(t, s, seed[0])
	create(t, s, seed[1])
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)

	started, began, err := seed[1].StartConversation(session, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), started, began...))
	got, err := s.Get(t.Context(), seed[1].ID())
	require.NoError(t, err)
	require.Equal(t, session, got.Conversation())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{seed[0], started}, snap.Personas)

	ended, finished := started.EndConversation(at)
	require.Len(t, finished, 1)
	require.NoError(t, s.Save(t.Context(), ended, finished...))
	got, err = s.Get(t.Context(), seed[1].ID())
	require.NoError(t, err)
	require.Empty(t, got.Conversation())
	require.Equal(t, seed[1], got)
}

func suggestionRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	first, err := domain.ParseSuggestionID("11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	second, err := domain.ParseSuggestionID("22222222-2222-4222-8222-222222222222")
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a logo, \"quoted\"\nwith a newline")
	require.NoError(t, err)

	suggested, one, err := host.SuggestGoal(first, brief, "", at)
	require.NoError(t, err)
	suggested, two, err := suggested.SuggestGoal(second, brief, "", at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), suggested, append(one, two...)...))
	got, err := s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.Equal(t, suggested, got)

	rest, resolved, err := suggested.DismissSuggestion(first, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), rest, resolved...))
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{rest}, snap.Personas)

	empty, resolved, err := rest.AcceptSuggestion(second, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), empty, resolved...))
	got, err = s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.Equal(t, host, got)
}

func queueRoundTrip(t *testing.T, s Store) {
	seed := team(t, 1)
	create(t, s, seed[0])
	first, err := domain.ParseMessageID("11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	second, err := domain.ParseMessageID("22222222-2222-4222-8222-222222222222")
	require.NoError(t, err)
	hello, err := domain.ParsePrompt("héllo \"quoted\"\nwith a newline")
	require.NoError(t, err)
	again, err := domain.ParsePrompt("again")
	require.NoError(t, err)

	queued, one := seed[0].Enqueue(first, hello, at)
	queued, two := queued.Enqueue(second, again, at)
	require.NoError(t, s.Save(t.Context(), queued, append(one, two...)...))
	got, err := s.Get(t.Context(), seed[0].ID())
	require.NoError(t, err)
	require.Equal(t, queued, got)

	rest, delivered, err := queued.Deliver(first, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), rest, delivered...))
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{rest}, snap.Personas)

	empty, delivered, err := rest.Deliver(second, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), empty, delivered...))
	got, err = s.Get(t.Context(), seed[0].ID())
	require.NoError(t, err)
	require.Equal(t, seed[0], got)
}

func updatePersona(t *testing.T, s Store) {
	seed := team(t, 2)
	create(t, s, seed[0])
	create(t, s, seed[1])
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)

	got, err := s.UpdatePersona(t.Context(), seed[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.StartConversation(session, at)
	})
	require.NoError(t, err)
	require.Equal(t, session, got.Conversation())
	stored, err := s.Get(t.Context(), seed[1].ID())
	require.NoError(t, err)
	require.Equal(t, got, stored)

	refused, err := s.UpdatePersona(t.Context(), seed[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		_, _, err := p.StartConversation(session, at)
		return p, nil, err
	})
	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, stored, refused)

	_, err = s.UpdatePersona(t.Context(), "nobody", func(p domain.Persona) (domain.Persona, []domain.Event, error) { return p, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 3, snap.AsOf, "two creations and one conversation, nothing for the refused or unknown updates")
}

func requireOneHost(t *testing.T, personas []domain.Persona) {
	t.Helper()
	hosts := 0
	for _, p := range personas {
		if p.Role() == domain.RoleHost {
			hosts++
		}
	}
	require.Equal(t, 1, hosts, "exactly one persona holds the host role")
}

func customPersona(t *testing.T) domain.Persona {
	t.Helper()
	name, err := domain.ParseName("Celeste")
	require.NoError(t, err)
	brief, err := domain.ParsePersonaBrief("Keep it short.\n\tTalk plainly, \"quoted\".")
	require.NoError(t, err)
	added, _, err := domain.AddPersona(team(t, 1), nil, "celeste", name, domain.RolePM, brief, at)
	require.NoError(t, err)
	return added
}

func customRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)

	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, added, got)
	require.Equal(t, "Keep it short.\n\tTalk plainly, \"quoted\".", got.Brief().String())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{host, got}, snap.Personas)

	cleared, events, err := got.SetBrief(domain.PersonaBrief{}, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), cleared, events...))
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Empty(t, got.Brief().String())
}

func sampleLook(t testing.TB) domain.Look {
	t.Helper()
	look, err := domain.ParseLook(domain.LookParts{
		Skin: "#f0d6c2", Hair: "#8fb4d9", Hair2: "#2f5d9a", Style: "long", Shirt: "#eef1f8", Outfit: "ziphoodie", Pattern: "stripes",
		Accent: "#e07a5f", Under: "#b4bccb", Bottom: "skirt", Pants: "#2d3552", Shoes: "#e8e8ee", Frame: "#d8dee8", Beard: "#3a2a22",
		Accessories: []string{"headset", "freckles"},
	})
	require.NoError(t, err)
	return look
}

func sampleTitle(t testing.TB) domain.JobTitle {
	t.Helper()
	title, err := domain.ParseJobTitle("Chief of Vibes")
	require.NoError(t, err)
	return title
}

func sampleProps(t testing.TB) domain.DeskProps {
	t.Helper()
	props, err := domain.ParseDeskProps([]string{"books", "plant", "mug"})
	require.NoError(t, err)
	return props
}

func lookRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.True(t, got.Look().IsZero(), "a persona starts with no look")

	look := sampleLook(t)
	styled, events, err := got.SetLook(look, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), styled, events...))
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, styled, got)
	require.Equal(t, look.Parts(), got.Look().Parts())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{host, styled}, snap.Personas)
	require.True(t, snap.Personas[0].Look().IsZero(), "a pack persona has none")

	renamed, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(domainName(t, "Celeste B."), at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.Equal(t, look.Parts(), renamed.Look().Parts(), "other updates keep the look")

	cleared, events, err := renamed.SetLook(domain.Look{}, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), cleared, events...))
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.True(t, got.Look().IsZero())

	_, err = s.UpdatePersona(t.Context(), "nobody", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(look, at)
	})
	require.ErrorIs(t, err, domain.ErrNotFound)

	dressed, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(look, at)
	})
	require.NoError(t, err, "a pack persona can be dressed too")
	require.Equal(t, look.Parts(), dressed.Look().Parts())
	got, err = s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.Equal(t, look.Parts(), got.Look().Parts())
	undressed, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(domain.Look{}, at)
	})
	require.NoError(t, err)
	require.True(t, undressed.Look().IsZero(), "clearing the override returns to the show's look")
	got, err = s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.True(t, got.Look().IsZero())
}

func lookCases(t *testing.T, newStore StoreFactory) {
	t.Run("a persona keeps its look and clearing it brings back none", func(t *testing.T) { lookRoundTrip(t, newStore(t)) })
	t.Run("a pack persona sent home keeps the look the owner gave and is dressed again while away", func(t *testing.T) { tombstoneKeepsLook(t, newStore(t)) })
	t.Run("a stored look with pieces this build does not know still reads back and survives other updates", func(t *testing.T) { unknownLookSurvives(t, newStore(t)) })
}

func tombstoneKeepsLook(t *testing.T, s Store) {
	cast := team(t, 2)
	for _, p := range cast {
		create(t, s, p)
	}
	look := sampleLook(t)
	_, err := s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(look, at)
	})
	require.NoError(t, err)
	gone, err := s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return domain.DismissPersona([]domain.Persona{p}, nil, p.ID(), at)
	})
	require.NoError(t, err)
	require.Equal(t, look.Parts(), gone.Look().Parts())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, snap.Dismissed, 1)
	require.Equal(t, look.Parts(), snap.Dismissed[0].Look().Parts(), "the tombstone keeps its look")

	other, err := domain.ParseLook(domain.LookParts{Skin: "#c68642", Hair: "#2b2b2b", Style: "bun", Shirt: "#223344", Outfit: "blazer", Accessories: []string{"glasses"}})
	require.NoError(t, err)
	away, err := s.UpdatePersona(t.Context(), gone.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetLook(other, at)
	})
	require.NoError(t, err)
	require.True(t, away.Dismissed())
	got, err := s.Get(t.Context(), gone.ID())
	require.NoError(t, err)
	require.True(t, got.Dismissed())
	require.Equal(t, other.Parts(), got.Look().Parts(), "a look set while away is stored")
	require.NotEqual(t, look.Parts(), got.Look().Parts())

	back, err := s.UpdatePersona(t.Context(), gone.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rehire(at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.False(t, back.Dismissed())
	got, err = s.Get(t.Context(), gone.ID())
	require.NoError(t, err)
	require.Equal(t, other.Parts(), got.Look().Parts(), "hired back with the look they left in")
}

func unknownLookSurvives(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	future, err := domain.RestoreLook(domain.LookParts{Skin: "#f0d6c2", Hair: "#8fb4d9", Style: "long", Shirt: "#eef1f8", Outfit: "tuxedo", Accessories: []string{"halo", "headset"}})
	require.NoError(t, err)
	styled, events, err := added.SetLook(future, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), styled, events...))

	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, future.Parts(), got.Look().Parts())
	renamed, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(domainName(t, "Celeste B."), at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.Equal(t, future.Parts(), renamed.Look().Parts())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, future.Parts(), snap.Personas[1].Look().Parts())
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, "tuxedo", got.Look().Parts().Outfit, "the look was not erased by the update")
}

func domainName(t *testing.T, s string) domain.Name {
	t.Helper()
	n, err := domain.ParseName(s)
	require.NoError(t, err)
	return n
}

func updatePersonas(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	ids := []domain.PersonaID{added.ID(), host.ID()}

	swapped, err := s.UpdatePersonas(t.Context(), ids, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		swap, err := domain.SwapHost(current, added.ID(), domain.RolePM, at)
		return []domain.Persona{swap.NewHost, swap.OldHost}, swap.Events, err
	})
	require.NoError(t, err)
	require.Equal(t, domain.RoleHost, swapped[0].Role())
	require.Equal(t, domain.RolePM, swapped[1].Role())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{swapped[1], swapped[0]}, snap.Personas, "each persona keeps its place")
	requireOneHost(t, snap.Personas)
	require.EqualValues(t, 4, snap.AsOf, "two creations and two role changes")

	refused := errors.New("refused")
	_, err = s.UpdatePersonas(t.Context(), ids, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return current, nil, refused
	})
	require.ErrorIs(t, err, refused)

	_, err = s.UpdatePersonas(t.Context(), []domain.PersonaID{added.ID(), "nobody"}, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return current, nil, nil
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
	after, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, snap, after, "a refused or unknown update changes nothing")
}

func tombstoneRoundTrip(t *testing.T, s Store) {
	cast := team(t, 3)
	for _, p := range cast {
		create(t, s, p)
	}
	session, err := domain.ParseSessionID("0b1d6a2e-3c4f-4b5a-8c7d-9e0f1a2b3c4d")
	require.NoError(t, err)
	talking, events, err := cast[2].StartConversation(session, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), talking, events...))

	gone, err := s.UpdatePersona(t.Context(), talking.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return domain.DismissPersona([]domain.Persona{p}, nil, p.ID(), at)
	})
	require.NoError(t, err)
	require.True(t, gone.Dismissed())

	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, cast[:2], snap.Personas, "the roster does not list a persona who was sent home")
	require.Equal(t, []domain.Persona{gone}, snap.Dismissed)

	got, err := s.Get(t.Context(), gone.ID())
	require.NoError(t, err)
	require.Equal(t, gone, got, "history can still read who it was")
	require.Equal(t, session, got.Conversation(), "the memory stays with the tombstone")
	require.Equal(t, at, got.DismissedAt())

	again, err := s.Get(t.Context(), cast[0].ID())
	require.NoError(t, err)
	require.False(t, again.Dismissed())

	back, err := s.UpdatePersona(t.Context(), gone.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rehire(at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.False(t, back.Dismissed())
	require.Equal(t, talking, back, "hired back as they were, with their name, role and conversation")
	snap, err = s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{cast[0], cast[1], talking}, snap.Personas, "hired back into the place they had")
	require.Empty(t, snap.Dismissed)
	require.EqualValues(t, 6, snap.AsOf, "three creations, a conversation, a dismissal and a return")
}

func pendingRoundTrip(t *testing.T, s Store) {
	cast := team(t, 4)
	for _, p := range cast {
		create(t, s, p)
	}
	leaving, incoming, changing := cast[1].ID(), cast[2].ID(), cast[3].ID()
	_, err := s.UpdatePersonas(t.Context(), []domain.PersonaID{leaving, incoming}, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		going, events := rows[0].WaitToGoHome(at)
		hosting, more := rows[1].WaitToHost(domain.RoleBuilder, at)
		return []domain.Persona{going, hosting}, append(events, more...), nil
	})
	require.NoError(t, err)
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.True(t, snap.Personas[1].GoingHome())
	role, pending := snap.Personas[2].HostSwap()
	require.True(t, pending)
	require.Equal(t, domain.RoleBuilder, role)
	got, err := s.Get(t.Context(), incoming)
	require.NoError(t, err)
	require.Equal(t, snap.Personas[2], got)

	gone, err := s.UpdatePersona(t.Context(), leaving, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return domain.DismissPersona([]domain.Persona{p}, nil, p.ID(), at)
	})
	require.NoError(t, err)
	require.False(t, gone.GoingHome(), "the send-home is applied, so nothing waits any more")
	kept, err := s.UpdatePersona(t.Context(), incoming, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.CancelPending(at)
	})
	require.NoError(t, err)
	_, pending = kept.HostSwap()
	require.False(t, pending)
	got, err = s.Get(t.Context(), incoming)
	require.NoError(t, err)
	require.Equal(t, kept, got)
	snap, err = s.Snapshot(t.Context())
	require.NoError(t, err)
	require.EqualValues(t, 8, snap.AsOf, "four creations, two pending changes, a dismissal and a cancel")

	waiting, err := s.UpdatePersona(t.Context(), changing, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.WaitForRole(domain.RoleQA, at)
		return next, events, nil
	})
	require.NoError(t, err)
	got, err = s.Get(t.Context(), changing)
	require.NoError(t, err)
	require.Equal(t, waiting, got)
	role, pending = got.RoleChange()
	require.True(t, pending)
	require.Equal(t, domain.RoleQA, role)
	changed, err := s.UpdatePersona(t.Context(), changing, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.ChangeRole(domain.RoleQA, at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.False(t, changed.ChangeWaits())
	got, err = s.Get(t.Context(), changing)
	require.NoError(t, err)
	require.Equal(t, changed, got)
}

func seedTogether(t *testing.T, s Store) {
	seed := team(t, 2)
	events := []domain.Event{seed[0].Created(at), seed[1].Created(at)}
	require.NoError(t, s.Seed(t.Context(), seed, events...))

	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, seed, snap.Personas)
	require.EqualValues(t, 2, snap.AsOf)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.Equal(t, seed[1].Created(at), entries[1].Event)
}

func severalLeaveTogether(t *testing.T, s Store) {
	cast := team(t, 4)
	for _, p := range cast {
		create(t, s, p)
	}
	ids := []domain.PersonaID{cast[1].ID(), cast[2].ID(), cast[3].ID()}
	_, err := s.UpdatePersonas(t.Context(), ids, func(rows []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		var gone []domain.Persona
		var events []domain.Event
		for _, p := range rows {
			next, more := p.GoHome(at)
			gone, events = append(gone, next), append(events, more...)
		}
		return gone, events, nil
	})
	require.NoError(t, err)

	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, cast[:1], snap.Personas)
	require.Len(t, snap.Dismissed, 3)
	entries, err := s.After(t.Context(), 4, 10)
	require.NoError(t, err)
	require.Len(t, entries, 3, "three dismissals")

	_, err = s.UpdatePersonas(t.Context(), []domain.PersonaID{cast[0].ID(), "nobody"}, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return current, nil, nil
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
	after, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, snap, after, "a refused update changes nothing")
}

func sendingHome(t *testing.T, newStore StoreFactory) {
	t.Run("a persona sent home stays readable and off the roster until hired back with everything it had", func(t *testing.T) { tombstoneRoundTrip(t, newStore(t)) })
	t.Run("seeding saves every persona and its events together", func(t *testing.T) { seedTogether(t, newStore(t)) })
	t.Run("several personas sent home leave in the same update", func(t *testing.T) { severalLeaveTogether(t, newStore(t)) })
}

func seatPersona(t *testing.T, s Store, id domain.PersonaID, desk domain.DeskID) error {
	t.Helper()
	_, err := s.UpdatePersona(t.Context(), id, func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.SetDesk(desk, at)
		return next, events, nil
	})
	return err
}

func deskOfPersona(t *testing.T, s Store, id domain.PersonaID) domain.DeskID {
	t.Helper()
	got, err := s.Get(t.Context(), id)
	require.NoError(t, err)
	return got.Desk()
}

func deskCrew(t *testing.T, newStore StoreFactory) (Store, []domain.Persona) {
	t.Helper()
	s := newStore(t)
	people := team(t, 3)
	for _, p := range people {
		create(t, s, p)
	}
	return s, people
}

func exchangeDesks(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
	a, ea := current[0].SetDesk(current[1].Desk(), at)
	b, eb := current[1].SetDesk(current[0].Desk(), at)
	return []domain.Persona{a, b}, append(ea, eb...), nil
}

func deskRoundTrip(t *testing.T, newStore StoreFactory) {
	t.Run("a desk is stored, read back by id and in the roster, and cleared to none", func(t *testing.T) {
		s, people := deskCrew(t, newStore)
		require.NoError(t, seatPersona(t, s, people[1].ID(), "fife"))

		require.Equal(t, domain.DeskID("fife"), deskOfPersona(t, s, people[1].ID()))
		snap, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Equal(t, domain.DeskID("fife"), snap.Personas[1].Desk())
		require.Equal(t, domain.DeskID(""), snap.Personas[2].Desk())
		require.NoError(t, seatPersona(t, s, people[1].ID(), ""))
		require.Equal(t, domain.DeskID(""), deskOfPersona(t, s, people[1].ID()))
	})

	t.Run("a second persona on a desk someone holds is a conflict and changes nothing", func(t *testing.T) {
		s, people := deskCrew(t, newStore)
		require.NoError(t, seatPersona(t, s, people[1].ID(), "fife"))
		before, err := s.Snapshot(t.Context())
		require.NoError(t, err)

		err = seatPersona(t, s, people[2].ID(), "fife")

		require.ErrorIs(t, err, domain.ErrConflict)
		after, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Equal(t, before, after, "neither the row nor the event was written")
	})

	t.Run("a swap exchanges two explicit desks in one update and a failing change leaves both", func(t *testing.T) {
		s, people := deskCrew(t, newStore)
		require.NoError(t, seatPersona(t, s, people[1].ID(), "fife"))
		require.NoError(t, seatPersona(t, s, people[2].ID(), "bansuri"))
		ids := []domain.PersonaID{people[1].ID(), people[2].ID()}

		_, err := s.UpdatePersonas(t.Context(), ids, exchangeDesks)

		require.NoError(t, err)
		require.Equal(t, domain.DeskID("bansuri"), deskOfPersona(t, s, people[1].ID()))
		require.Equal(t, domain.DeskID("fife"), deskOfPersona(t, s, people[2].ID()))
		refused := errors.New("refused")
		_, err = s.UpdatePersonas(t.Context(), ids, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
			swapped, events, _ := exchangeDesks(current)
			return swapped, events, refused
		})
		require.ErrorIs(t, err, refused)
		require.Equal(t, domain.DeskID("bansuri"), deskOfPersona(t, s, people[1].ID()))
	})

	deskRefusals(t, newStore)
}

func deskRefusals(t *testing.T, newStore StoreFactory) {
	t.Run("a change that would put a second persona on a held desk is refused whole", func(t *testing.T) {
		s, people := deskCrew(t, newStore)
		require.NoError(t, seatPersona(t, s, people[1].ID(), "fife"))
		require.NoError(t, seatPersona(t, s, people[2].ID(), "bansuri"))

		_, err := s.UpdatePersonas(t.Context(), []domain.PersonaID{people[1].ID()}, func(current []domain.Persona) ([]domain.Persona, []domain.Event, error) {
			next, events := current[0].SetDesk("bansuri", at)
			return []domain.Persona{next}, events, nil
		})

		require.ErrorIs(t, err, domain.ErrConflict)
		require.Equal(t, domain.DeskID("fife"), deskOfPersona(t, s, people[1].ID()))
	})

	t.Run("a persona sent home is saved with no desk and its desk can be taken", func(t *testing.T) {
		s, people := deskCrew(t, newStore)
		require.NoError(t, seatPersona(t, s, people[1].ID(), "fife"))
		_, err := s.UpdatePersona(t.Context(), people[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			gone, events := p.GoHome(at)
			return gone, events, nil
		})
		require.NoError(t, err)

		require.NoError(t, seatPersona(t, s, people[2].ID(), "fife"))
		require.Equal(t, domain.DeskID(""), deskOfPersona(t, s, people[1].ID()))
	})

	deskTombstone(t, newStore)

	t.Run("seeding two personas on one desk is refused whole", func(t *testing.T) {
		s := newStore(t)
		people := team(t, 3)
		a, _ := people[1].SetDesk("fife", at)
		b, _ := people[2].SetDesk("fife", at)

		err := s.Seed(t.Context(), []domain.Persona{a, b})

		require.ErrorIs(t, err, domain.ErrConflict)
		snap, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Empty(t, snap.Personas)
	})
}

func updateCreates(t *testing.T, s Store) {
	people := team(t, 3)
	create(t, s, people[0])
	create(t, s, people[1])
	pinned, _ := people[1].SetDesk("fife", at)
	newcomer := people[2]

	_, err := s.UpdatePersonas(t.Context(), []domain.PersonaID{people[1].ID()}, func([]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return []domain.Persona{newcomer, pinned}, []domain.Event{domain.PersonaDeskSet{PersonaID: pinned.ID(), To: "fife", At: at}, newcomer.Created(at)}, nil
	})

	require.NoError(t, err)
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.PersonaID{people[0].ID(), people[1].ID(), people[2].ID()}, []domain.PersonaID{snap.Personas[0].ID(), snap.Personas[1].ID(), snap.Personas[2].ID()})
	require.Equal(t, snap.Personas, snap.Everyone, "everyone is the roster when nobody was sent home")
	require.Equal(t, domain.DeskID("fife"), snap.Personas[1].Desk())
	require.EqualValues(t, 4, snap.AsOf, "two creations, the pin and the third creation")
}

func updatingSeveral(t *testing.T, newStore StoreFactory) {
	t.Run("a persona keeps its model tier and notes switch, and other updates leave them", func(t *testing.T) { editorRoundTrip(t, newStore(t)) })
	t.Run("a persona keeps a named model in place of the tier", func(t *testing.T) { namedModelRoundTrip(t, newStore(t)) })
	t.Run("updating several personas applies every change and its events together or not at all", func(t *testing.T) { updatePersonas(t, newStore(t)) })
	t.Run("updating personas also creates one it was not given, after the others and with its events", func(t *testing.T) { updateCreates(t, newStore(t)) })
	t.Run("updating personas never overwrites a persona it did not read", func(t *testing.T) { updateRefusesUnread(t, newStore(t)) })
}

func updateRefusesUnread(t *testing.T, s Store) {
	people := team(t, 3)
	for _, p := range people {
		create(t, s, p)
	}
	renamed, _ := people[2].Rename(domainName(t, "Overwritten"), at)

	_, err := s.UpdatePersonas(t.Context(), []domain.PersonaID{people[1].ID()}, func([]domain.Persona) ([]domain.Persona, []domain.Event, error) {
		return []domain.Persona{renamed}, nil, nil
	})

	require.ErrorIs(t, err, domain.ErrConflict)
	got, err := s.Get(t.Context(), people[2].ID())
	require.NoError(t, err)
	require.Equal(t, people[2], got, "the unread row is untouched")
}

func deskTombstone(t *testing.T, newStore StoreFactory) {
	t.Run("a tombstone that still holds a desk does not block anyone from taking it", func(t *testing.T) {
		s := newStore(t)
		people := team(t, 3)
		for _, p := range people {
			create(t, s, p)
		}
		gone, events := people[1].GoHome(at)
		holding, _ := gone.SetDesk("fife", at)
		require.NoError(t, s.Save(t.Context(), holding, events...))

		require.NoError(t, seatPersona(t, s, people[2].ID(), "fife"))

		require.Equal(t, domain.DeskID("fife"), deskOfPersona(t, s, people[2].ID()))
	})
}

func namedModelRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	tiered, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetModel(domain.ModelTierFast, domain.Model{}, at)
	})
	require.NoError(t, err)
	require.Equal(t, domain.ModelTierFast, tiered.ModelTier())
	haiku, err := domain.ParseModelName("claude-haiku-4-5")
	require.NoError(t, err)
	named, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetModel(domain.ModelTierNone, haiku, at)
	})
	require.NoError(t, err)
	got, err := s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.Equal(t, named, got)
	require.Equal(t, "claude-haiku-4-5", got.ModelName().String(), "a named model is kept")
	require.False(t, got.ModelTier().Set(), "in place of the tier")
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, "claude-haiku-4-5", snap.Personas[0].ModelName().String(), "and listed")
}

func editorRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.False(t, got.ModelTier().Set(), "a persona starts with no tier")
	require.True(t, got.NotesEnabled(), "and with notes on")

	deep, events, err := got.SetModel(domain.ModelTierDeep, domain.Model{}, at)
	require.NoError(t, err)
	quiet, more, err := deep.SetNotesEnabled(false, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), quiet, append(events, more...)...))
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, quiet, got)
	require.Equal(t, domain.ModelTierDeep, got.ModelTier())
	require.False(t, got.NotesEnabled())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{host, quiet}, snap.Personas)

	renamed, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(domainName(t, "Celeste B."), at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.Equal(t, domain.ModelTierDeep, renamed.ModelTier(), "other updates keep the tier")
	require.False(t, renamed.NotesEnabled(), "and the notes switch")

	packTier, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetModel(domain.ModelTierFast, domain.Model{}, at)
	})
	require.NoError(t, err)
	require.Equal(t, domain.ModelTierFast, packTier.ModelTier(), "any persona may have a tier")

	back, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		cleared, events, err := p.SetModel(domain.ModelTierNone, domain.Model{}, at)
		if err != nil {
			return p, nil, err
		}
		on, more, err := cleared.SetNotesEnabled(true, at)
		return on, append(events, more...), err
	})
	require.NoError(t, err)
	require.False(t, back.ModelTier().Set())
	require.True(t, back.NotesEnabled())
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, back, got)

	require.False(t, got.OwnSetup(), "a persona starts without the owner's setup")
	setUp, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetOwnSetup(true, at)
	})
	require.NoError(t, err)
	require.True(t, setUp.OwnSetup())
	kept, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(domainName(t, "Erlich B."), at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.True(t, kept.OwnSetup(), "other updates keep the setup switch")
	got, err = s.Get(t.Context(), host.ID())
	require.NoError(t, err)
	require.Equal(t, kept, got)
}

func keptChoiceCases(t *testing.T, newStore StoreFactory) {
	t.Run("a custom persona keeps its access, brief and changed role", func(t *testing.T) { customRoundTrip(t, newStore(t)) })
	t.Run("a persona keeps its Chrome choice through other updates, a dismissal and a rehire", func(t *testing.T) { chromeChoiceRoundTrip(t, newStore(t)) })
}

func chromeChoiceRoundTrip(t *testing.T, s Store) {
	at := time.Date(2026, time.December, 22, 9, 0, 0, 0, time.UTC)
	host, builder := domain.Cast()[0], domain.Cast()[1]
	require.NoError(t, s.Seed(t.Context(), []domain.Persona{host, builder}))
	apply := func(change func(domain.Persona) (domain.Persona, []domain.Event, error)) domain.Persona {
		p, err := s.UpdatePersona(t.Context(), builder.ID(), change)
		require.NoError(t, err)
		return p
	}
	for _, choice := range []domain.ChromeChoice{domain.ChromeOn, domain.ChromeOff, domain.ChromeDefault, domain.ChromeOn} {
		set := apply(func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			return p.SetChrome(choice, at)
		})
		require.Equal(t, choice, set.Chrome())
		renamed := apply(func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			next, events := p.Rename(domainName(t, "Dinesh "+string(choice)), at)
			return next, events, nil
		})
		require.Equal(t, choice, renamed.Chrome(), "other updates keep the Chrome choice")
		apply(func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			next, events := p.GoHome(at)
			return next, events, nil
		})
		snap, err := s.Snapshot(t.Context())
		require.NoError(t, err)
		require.Len(t, snap.Dismissed, 1)
		require.Equal(t, choice, snap.Dismissed[0].Chrome(), "a persona sent home keeps it")
		back := apply(func(p domain.Persona) (domain.Persona, []domain.Event, error) {
			next, events := p.Rehire(at)
			return next, events, nil
		})
		require.Equal(t, choice, back.Chrome(), "a persona hired back keeps it")
		got, err := s.Get(t.Context(), builder.ID())
		require.NoError(t, err)
		require.Equal(t, back, got)
	}
}

func deskDressCases(t *testing.T, newStore StoreFactory) {
	t.Run("a persona keeps its title and props, a blank title and no props clear them, other updates keep them", func(t *testing.T) { deskDressRoundTrip(t, newStore(t)) })
	t.Run("a title and props that today's rules would refuse are read back whole and the event log still reads", func(t *testing.T) { deskDressReadsBack(t, newStore(t)) })
	t.Run("a persona sent home keeps the title and props and is dressed again while away and hired back with them", func(t *testing.T) { deskDressTombstone(t, newStore(t)) })
}

func titleOf(t *testing.T, s string) domain.JobTitle {
	t.Helper()
	title, err := domain.ParseJobTitle(s)
	require.NoError(t, err)
	return title
}

func propsOf(t *testing.T, ids ...string) domain.DeskProps {
	t.Helper()
	props, err := domain.ParseDeskProps(ids)
	require.NoError(t, err)
	return props
}

func deskDressRoundTrip(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.True(t, got.JobTitle().IsZero(), "a persona starts with no title")
	require.Zero(t, got.DeskProps().Len(), "and no props")

	titled, events, err := got.SetJobTitle(titleOf(t, "Chief of Vibes"), at)
	require.NoError(t, err)
	dressed, more, err := titled.SetDeskProps(propsOf(t, "books", "plant"), at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), dressed, append(events, more...)...))
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, dressed, got)
	require.Equal(t, "Chief of Vibes", got.JobTitle().String())
	require.Equal(t, []string{"plant", "books"}, got.DeskProps().IDs())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{host, dressed}, snap.Personas)
	require.True(t, snap.Personas[0].JobTitle().IsZero())

	renamed, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(domainName(t, "Celeste B."), at)
		return next, events, nil
	})
	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", renamed.JobTitle().String(), "other updates keep the title")
	require.Equal(t, []string{"plant", "books"}, renamed.DeskProps().IDs(), "and the props")

	hostTitled, err := s.UpdatePersona(t.Context(), host.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetJobTitle(titleOf(t, "Head of Snacks"), at)
	})
	require.NoError(t, err, "a pack persona can have a title too")
	require.Equal(t, "Head of Snacks", hostTitled.JobTitle().String())

	cleared, err := s.UpdatePersona(t.Context(), added.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events, err := p.SetJobTitle(domain.JobTitle{}, at)
		if err != nil {
			return p, nil, err
		}
		next, more, err := next.SetDeskProps(domain.DeskProps{}, at)
		return next, append(events, more...), err
	})
	require.NoError(t, err)
	require.True(t, cleared.JobTitle().IsZero())
	require.Zero(t, cleared.DeskProps().Len())
	got, err = s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.True(t, got.JobTitle().IsZero())
	require.Zero(t, got.DeskProps().Len())

	_, err = s.UpdatePersona(t.Context(), "nobody", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetJobTitle(titleOf(t, "Ghost"), at)
	})
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func deskDressTombstone(t *testing.T, s Store) {
	cast := team(t, 2)
	for _, p := range cast {
		create(t, s, p)
	}
	_, err := s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events, err := p.SetJobTitle(titleOf(t, "Chief of Vibes"), at)
		if err != nil {
			return p, nil, err
		}
		next, more, err := next.SetDeskProps(propsOf(t, "mug", "lamp"), at)
		return next, append(events, more...), err
	})
	require.NoError(t, err)
	gone, err := s.UpdatePersona(t.Context(), cast[1].ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return domain.DismissPersona([]domain.Persona{p}, nil, p.ID(), at)
	})
	require.NoError(t, err)
	require.Equal(t, "Chief of Vibes", gone.JobTitle().String())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Len(t, snap.Dismissed, 1)
	require.Equal(t, "Chief of Vibes", snap.Dismissed[0].JobTitle().String(), "the tombstone keeps its title")
	require.Equal(t, []string{"mug", "lamp"}, snap.Dismissed[0].DeskProps().IDs(), "and its props")

	away, err := s.UpdatePersona(t.Context(), gone.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SetJobTitle(titleOf(t, "Night Watch"), at)
	})
	require.NoError(t, err)
	require.True(t, away.Dismissed())

	_, err = s.UpdatePersona(t.Context(), gone.ID(), func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rehire(at)
		return next, events, nil
	})
	require.NoError(t, err)
	got, err := s.Get(t.Context(), gone.ID())
	require.NoError(t, err)
	require.False(t, got.Dismissed())
	require.Equal(t, "Night Watch", got.JobTitle().String(), "hired back with the title they left with")
	require.Equal(t, []string{"mug", "lamp"}, got.DeskProps().IDs())
}

func deskDressReadsBack(t *testing.T, s Store) {
	host := team(t, 1)[0]
	create(t, s, host)
	added := customPersona(t)
	create(t, s, added)
	title := domain.RestoreJobTitle("\u03a9mega lead")
	props := domain.RestoreDeskProps([]string{"plant", "mug", "lamp", "figurine", "frame", "stickers", "telescope"})
	require.Equal(t, 7, props.Len())

	titled, events, err := added.SetJobTitle(title, at)
	require.NoError(t, err)
	dressed, more, err := titled.SetDeskProps(props, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), dressed, append(events, more...)...))

	got, err := s.Get(t.Context(), added.ID())
	require.NoError(t, err)
	require.Equal(t, "\u03a9mega lead", got.JobTitle().String())
	require.Equal(t, props.IDs(), got.DeskProps().IDs())
	snap, err := s.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []domain.Persona{host, dressed}, snap.Personas)
	entries, err := s.After(t.Context(), 0, 100)
	require.NoError(t, err)
	var sawTitle, sawProps bool
	for _, entry := range entries {
		switch e := entry.Event.(type) {
		case domain.PersonaTitleSet:
			sawTitle = true
			require.Equal(t, "\u03a9mega lead", e.JobTitle.String())
		case domain.PersonaPropsSet:
			sawProps = true
			require.Equal(t, props.IDs(), e.DeskProps.IDs())
		}
	}
	require.True(t, sawTitle && sawProps, "both events read back from the log")
}
