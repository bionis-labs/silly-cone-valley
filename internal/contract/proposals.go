package contract

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

func proposalIDOf(n int) domain.ProposalID {
	return domain.ProposalID(fmt.Sprintf("00000000-0000-4000-8000-%012d", n))
}

func proposalOf(t *testing.T, n int, persona domain.PersonaID, title string) (domain.NoteProposal, []domain.Event) {
	t.Helper()
	note, err := domain.ParseNote(title, "Ask for a failing test first.")
	require.NoError(t, err)
	p, events, err := domain.ProposeNote(proposalIDOf(n), persona, "run-1", note, at.Add(time.Duration(n)*time.Minute))
	require.NoError(t, err)
	return p, events
}

func Proposals(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("an added proposal comes back as it was written, with its event", func(t *testing.T) { proposalRoundTrip(t, newStore) })
	t.Run("the same proposal twice is refused and records nothing", func(t *testing.T) { proposalTwice(t, newStore) })
	t.Run("a persona over its pending cap is refused, and a decided proposal gives the room back", func(t *testing.T) { proposalPersonaCap(t, newStore) })
	t.Run("the total of pending proposals is capped across personas", func(t *testing.T) { proposalTotalCap(t, newStore) })
	t.Run("accepting stores the record and the event once, and a second accept changes nothing", func(t *testing.T) { proposalAcceptOnce(t, newStore) })
	t.Run("a rejected proposal keeps its reason and cannot be accepted", func(t *testing.T) { proposalRejectKeepsReason(t, newStore) })
	t.Run("an unknown proposal is not found", func(t *testing.T) { proposalUnknown(t, newStore) })
	t.Run("the listing holds every pending proposal and the last decided ones, in the order they were made", func(t *testing.T) { proposalListing(t, newStore) })
	t.Run("two accepts racing leave one decision and one event", func(t *testing.T) { proposalRace(t, newStore) })
	t.Run("two proposals racing for the last place leave exactly one in", func(t *testing.T) { proposalLastPlaceRace(t, newStore) })
	t.Run("the notes switch keeps the proposals flag through a save", func(t *testing.T) { proposalNotesSwitch(t, newStore) })
}

func proposalRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	p, events := proposalOf(t, 1, "gilfoyle", "Reviews")

	waiting, err := s.AddProposal(t.Context(), p, events...)

	require.NoError(t, err)
	require.Equal(t, 1, waiting)
	got, err := s.GetProposal(t.Context(), p.ID())
	require.NoError(t, err)
	require.Equal(t, p, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.IsType(t, domain.NoteProposed{}, entries[0].Event)
}

func proposalTwice(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	p, events := proposalOf(t, 1, "gilfoyle", "Reviews")
	_, err := s.AddProposal(t.Context(), p, events...)
	require.NoError(t, err)

	_, err = s.AddProposal(t.Context(), p, events...)

	require.ErrorIs(t, err, domain.ErrConflict)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func proposalPersonaCap(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n := 1; n <= domain.MaxPendingProposalsPerPersona; n++ {
		p, events := proposalOf(t, n, "gilfoyle", fmt.Sprintf("Note %d", n))
		waiting, err := s.AddProposal(t.Context(), p, events...)
		require.NoError(t, err)
		require.Equal(t, n, waiting)
	}
	over, events := proposalOf(t, 9001, "gilfoyle", "One too many")
	_, err := s.AddProposal(t.Context(), over, events...)
	require.ErrorIs(t, err, domain.ErrConflict)
	_, err = s.GetProposal(t.Context(), over.ID())
	require.ErrorIs(t, err, domain.ErrNotFound)
	other, otherEvents := proposalOf(t, 9002, "dinesh", "Elsewhere")
	_, err = s.AddProposal(t.Context(), other, otherEvents...)
	require.NoError(t, err, "the cap is per persona")

	_, err = s.UpdateProposal(t.Context(), proposalIDOf(1), func(p domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return p.Reject("", at)
	})
	require.NoError(t, err)
	_, err = s.AddProposal(t.Context(), over, events...)
	require.NoError(t, err)
}

func proposalTotalCap(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n := 1; n <= domain.MaxPendingProposals; n++ {
		persona := domain.PersonaID(fmt.Sprintf("persona-%d", n/domain.MaxPendingProposalsPerPersona))
		p, events := proposalOf(t, n, persona, fmt.Sprintf("Note %d", n))
		_, err := s.AddProposal(t.Context(), p, events...)
		require.NoError(t, err)
	}
	over, events := proposalOf(t, 9003, "persona-fresh", "One too many")

	_, err := s.AddProposal(t.Context(), over, events...)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func proposalAcceptOnce(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	p, events := proposalOf(t, 1, "gilfoyle", "Reviews")
	_, err := s.AddProposal(t.Context(), p, events...)
	require.NoError(t, err)

	first, err := s.UpdateProposal(t.Context(), p.ID(), func(cur domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return cur.Accept("personas/gilfoyle/notes/20261125-120100-reviews", at)
	})
	require.NoError(t, err)
	again, err := s.UpdateProposal(t.Context(), p.ID(), func(cur domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return cur.Accept("personas/gilfoyle/notes/other", at.Add(time.Hour))
	})

	require.NoError(t, err)
	require.Equal(t, first, again)
	require.Equal(t, domain.ProposalAccepted, again.State())
	require.Equal(t, domain.RecordID("personas/gilfoyle/notes/20261125-120100-reviews"), again.Record())
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2, "proposed and accepted, nothing for the second accept")
	require.IsType(t, domain.NoteAccepted{}, entries[1].Event)
}

func proposalRejectKeepsReason(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	p, events := proposalOf(t, 1, "gilfoyle", "Reviews")
	_, err := s.AddProposal(t.Context(), p, events...)
	require.NoError(t, err)

	rejected, err := s.UpdateProposal(t.Context(), p.ID(), func(cur domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return cur.Reject("Too vague.", at)
	})
	require.NoError(t, err)
	_, err = s.UpdateProposal(t.Context(), p.ID(), func(cur domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
		return cur.Accept("personas/gilfoyle/notes/x", at)
	})

	require.ErrorIs(t, err, domain.ErrConflict)
	got, err := s.GetProposal(t.Context(), p.ID())
	require.NoError(t, err)
	require.Equal(t, rejected, got)
	require.Equal(t, "Too vague.", got.Reason())
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2, "the refused accept recorded nothing")
}

func proposalUnknown(t *testing.T, newStore StoreFactory) {
	s := newStore(t)

	_, err := s.GetProposal(t.Context(), proposalIDOf(7))
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = s.UpdateProposal(t.Context(), proposalIDOf(7), func(p domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) { return p, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func proposalListing(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n := 1; n <= 5; n++ {
		p, events := proposalOf(t, n, "gilfoyle", fmt.Sprintf("Note %d", n))
		_, err := s.AddProposal(t.Context(), p, events...)
		require.NoError(t, err)
	}
	for _, n := range []int{1, 2, 3} {
		_, err := s.UpdateProposal(t.Context(), proposalIDOf(n), func(p domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
			return p.Reject("", at)
		})
		require.NoError(t, err)
	}

	snap, err := s.Proposals(t.Context(), 2)

	require.NoError(t, err)
	var ids []domain.ProposalID
	for _, p := range snap.Proposals {
		ids = append(ids, p.ID())
	}
	require.Equal(t, []domain.ProposalID{proposalIDOf(4), proposalIDOf(5), proposalIDOf(2), proposalIDOf(3)}, ids)
	require.Equal(t, uint64(8), snap.AsOf, "five proposed and three rejected")
	none, err := s.Proposals(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, none.Proposals, 2)
}

func proposalRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	p, events := proposalOf(t, 1, "gilfoyle", "Reviews")
	_, err := s.AddProposal(t.Context(), p, events...)
	require.NoError(t, err)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, err := s.UpdateProposal(t.Context(), p.ID(), func(cur domain.NoteProposal) (domain.NoteProposal, []domain.Event, error) {
				return cur.Accept("personas/gilfoyle/notes/x", at)
			})
			require.NoError(t, err)
		})
	}
	wg.Wait()

	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	var kinds []string
	for _, e := range entries {
		kinds = append(kinds, e.Event.EventName())
	}
	require.Equal(t, []string{"memory.proposed", "memory.accepted"}, kinds)
}

func proposalNotesSwitch(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	host := team(t, 1)[0]
	create(t, s, host)
	asking, events, err := host.SetNotes(true, true, at)
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context(), asking, events...))

	got, err := s.Get(t.Context(), host.ID())

	require.NoError(t, err)
	require.Equal(t, domain.NotesProposed, got.NotesMode())
	require.Equal(t, asking, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, []feed.Entry{
		{Seq: 1, Event: host.Created(at)},
		{Seq: 2, Event: domain.PersonaMemorySet{PersonaID: host.ID(), NotesEnabled: true, Proposals: true, At: at}},
	}, entries)
}

func proposalLastPlaceRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	for n := 1; n < domain.MaxPendingProposalsPerPersona; n++ {
		p, events := proposalOf(t, n, "gilfoyle", fmt.Sprintf("Note %d", n))
		_, err := s.AddProposal(t.Context(), p, events...)
		require.NoError(t, err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		p, events := proposalOf(t, 9100+i, "gilfoyle", fmt.Sprintf("Last %d", i))
		wg.Go(func() { _, errs[i] = s.AddProposal(t.Context(), p, events...) })
	}
	wg.Wait()

	require.True(t, (errs[0] == nil) != (errs[1] == nil), "one gets the place and one is refused: %v / %v", errs[0], errs[1])
	refused := errs[0]
	if refused == nil {
		refused = errs[1]
	}
	require.ErrorIs(t, refused, domain.ErrConflict)
	snap, err := s.Proposals(t.Context(), 0)
	require.NoError(t, err)
	require.Len(t, snap.Proposals, domain.MaxPendingProposalsPerPersona)
	duplicate, events := proposalOf(t, 1, "gilfoyle", "Note 1")
	_, err = s.AddProposal(t.Context(), duplicate, events...)
	require.ErrorIs(t, err, domain.ErrConflict, "a repeated id is refused, whatever the room")
}
