package contract

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func askIDOf(n int) domain.AskID {
	return domain.AskID(fmt.Sprintf("00000000-0000-4000-9000-%012d", n))
}

func sampleQuestion() domain.AskInput {
	return domain.AskInput{Kind: domain.AskQuestion, Why: "The cache needs a store.", DecideByMinutes: 120, Body: domain.AskBody{Items: []domain.AskItem{{
		Header: "Database", Question: "Which database?", MultiSelect: true,
		Options:     []domain.AskOption{{Label: "SQLite", Description: "One file."}, {Label: "Postgres", Description: "A server.", Preview: "  indented\nlines"}},
		Recommended: []string{"SQLite", "Postgres"},
	}}}}
}

func askOf(t *testing.T, n int, persona domain.PersonaID, in domain.AskInput) (domain.Ask, []domain.Event) {
	t.Helper()
	origin := domain.AskOrigin{Persona: persona, Run: "run-1", In: domain.AskedInRoom, Task: "task-1", Goal: "goal-1", Room: "room-1"}
	a, events, err := domain.OpenAsk(askIDOf(n), origin, in, at.Add(time.Duration(n)*time.Minute))
	require.NoError(t, err)
	return a, events
}

func Asks(t *testing.T, newStore StoreFactory) {
	t.Helper()
	t.Run("an added question comes back as it was written, with its event", func(t *testing.T) { askRoundTrip(t, newStore) })
	t.Run("a plan comes back as it was written", func(t *testing.T) { askPlanRoundTrip(t, newStore) })
	t.Run("the same question twice is refused and records nothing", func(t *testing.T) { askTwice(t, newStore) })
	t.Run("an answer, its delivery and a withdrawal are kept with their events", func(t *testing.T) { askLifecycle(t, newStore) })
	t.Run("a refused change keeps the question and records nothing", func(t *testing.T) { askRefusedChange(t, newStore) })
	t.Run("the listing holds every open question in order and the last closed ones, newest first", func(t *testing.T) { askListing(t, newStore) })
	t.Run("the last closed questions are the ones that closed last, to the fraction of a second, not the last asked", func(t *testing.T) { askClosedOrder(t, newStore) })
	t.Run("only an answer or dismissal not yet delivered waits for delivery", func(t *testing.T) { askUndelivered(t, newStore) })
	t.Run("two answers racing leave one answer and one event", func(t *testing.T) { askRace(t, newStore) })
	t.Run("an unknown question is not found", func(t *testing.T) { askUnknown(t, newStore) })
	t.Run("a persona's questions come back in order with the sequence of the event that opened each", func(t *testing.T) { askAskedBy(t, newStore) })
	t.Run("a colleague question keeps its role, its hand-off and who answered it, and comes back handed to that persona at the hand-off's sequence", func(t *testing.T) { askColleague(t, newStore) })
}

func askAskedBy(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	first, events := askOf(t, 1, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), first, events...))
	other, events := askOf(t, 2, "dinesh", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), other, events...))
	second, events := askOf(t, 3, "gilfoyle", domain.AskInput{Kind: domain.AskPlan, Body: domain.AskBody{Title: "Cache layer", Plan: "1. Store."}})
	require.NoError(t, s.AddAsk(t.Context(), second, events...))
	_, err := s.UpdateAsk(t.Context(), first.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) { return cur.Dismiss("", at.Add(time.Hour)) })
	require.NoError(t, err)

	asked, err := s.AskedBy(t.Context(), "gilfoyle")

	require.NoError(t, err)
	require.Len(t, asked, 2)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	opened := map[domain.AskID]uint64{}
	for _, e := range entries {
		if o, ok := e.Event.(domain.AskOpened); ok {
			opened[o.AskID] = e.Seq
		}
	}
	require.Equal(t, first.ID(), asked[0].Ask.ID())
	require.Equal(t, domain.AskStateDismissed, asked[0].Ask.State())
	require.Equal(t, opened[first.ID()], asked[0].Seq)
	require.Equal(t, second.ID(), asked[1].Ask.ID())
	require.Equal(t, opened[second.ID()], asked[1].Seq)
	none, err := s.AskedBy(t.Context(), "richard")
	require.NoError(t, err)
	require.Empty(t, none)
}

func askRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", sampleQuestion())

	require.NoError(t, s.AddAsk(t.Context(), a, events...))

	got, err := s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.Equal(t, a, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.Equal(t, events[0], entries[0].Event)
}

func askPlanRoundTrip(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", domain.AskInput{Kind: domain.AskPlan, Blocking: true, Body: domain.AskBody{Title: "Cache layer", Plan: "1. Store.\n2. Wire."}})

	require.NoError(t, s.AddAsk(t.Context(), a, events...))

	got, err := s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.Equal(t, a, got)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, events[0], entries[0].Event)
}

func askTwice(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), a, events...))

	err := s.AddAsk(t.Context(), a, events...)

	require.ErrorIs(t, err, domain.ErrConflict)
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func askLifecycle(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), a, events...))
	answer := domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"Postgres"}, Other: "and a replica"}}, Note: "We run it."}

	answered, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.Respond(answer, at.Add(time.Hour))
	})
	require.NoError(t, err)
	delivered, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.Deliver("run-2", domain.AskRouteNextRun, at.Add(2*time.Hour))
	})
	require.NoError(t, err)

	got, err := s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.Equal(t, delivered, got)
	require.Equal(t, domain.AskStateAnswered, got.State())
	require.Equal(t, answered.Answer(), got.Answer())
	require.Equal(t, domain.AskDelivery{Run: "run-2", Route: domain.AskRouteNextRun, At: at.Add(2 * time.Hour)}, got.Delivery())

	b, events := askOf(t, 2, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), b, events...))
	withdrawn, err := s.UpdateAsk(t.Context(), b.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.Withdraw("run-3", "gilfoyle", "Found it.", at.Add(time.Hour))
	})
	require.NoError(t, err)
	got, err = s.GetAsk(t.Context(), b.ID())
	require.NoError(t, err)
	require.Equal(t, withdrawn, got)

	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	var names []string
	for _, e := range entries {
		names = append(names, e.Event.EventName())
	}
	require.Equal(t, []string{"ask.opened", "ask.answered", "ask.delivered", "ask.opened", "ask.withdrawn"}, names)
}

func askRefusedChange(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), a, events...))
	refusal := errors.New("no")

	got, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		dismissed, events, _ := cur.Dismiss("", at)
		return dismissed, events, refusal
	})

	require.ErrorIs(t, err, refusal)
	require.Equal(t, a, got)
	stored, err := s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.True(t, stored.Open())
	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func askListing(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var ids []domain.AskID
	for n := 1; n <= 5; n++ {
		a, events := askOf(t, n, "gilfoyle", sampleQuestion())
		require.NoError(t, s.AddAsk(t.Context(), a, events...))
		ids = append(ids, a.ID())
	}
	for _, id := range []domain.AskID{ids[0], ids[2], ids[3]} {
		_, err := s.UpdateAsk(t.Context(), id, func(cur domain.Ask) (domain.Ask, []domain.Event, error) { return cur.Dismiss("", at.Add(time.Hour)) })
		require.NoError(t, err)
	}

	snap, err := s.Asks(t.Context(), 2)

	require.NoError(t, err)
	require.Equal(t, []domain.AskID{ids[1], ids[4]}, askIDs(snap.Open))
	require.Equal(t, []domain.AskID{ids[3], ids[2]}, askIDs(snap.Closed))
	require.Equal(t, uint64(8), snap.AsOf)
}

func askClosedOrder(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var ids []domain.AskID
	for n := 1; n <= 4; n++ {
		a, events := askOf(t, n, "gilfoyle", sampleQuestion())
		require.NoError(t, s.AddAsk(t.Context(), a, events...))
		ids = append(ids, a.ID())
	}
	closings := []struct {
		id    domain.AskID
		after time.Duration
	}{{ids[3], 0}, {ids[0], 500 * time.Millisecond}, {ids[2], 1500 * time.Millisecond}, {ids[1], 250 * time.Millisecond}}
	for _, c := range closings {
		_, err := s.UpdateAsk(t.Context(), c.id, func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
			return cur.Dismiss("", at.Add(time.Hour+c.after))
		})
		require.NoError(t, err)
	}

	snap, err := s.Asks(t.Context(), 3)

	require.NoError(t, err)
	require.Equal(t, []domain.AskID{ids[2], ids[0], ids[1]}, askIDs(snap.Closed))
}

func askUndelivered(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	var ids []domain.AskID
	for n := 1; n <= 4; n++ {
		a, events := askOf(t, n, "gilfoyle", sampleQuestion())
		require.NoError(t, s.AddAsk(t.Context(), a, events...))
		ids = append(ids, a.ID())
	}
	change := func(id domain.AskID, do func(domain.Ask) (domain.Ask, []domain.Event, error)) {
		_, err := s.UpdateAsk(t.Context(), id, do)
		require.NoError(t, err)
	}
	change(ids[0], func(cur domain.Ask) (domain.Ask, []domain.Event, error) { return cur.Dismiss("", at) })
	change(ids[1], func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.Withdraw("run-1", "gilfoyle", "", at)
	})
	change(ids[2], func(cur domain.Ask) (domain.Ask, []domain.Event, error) { return cur.Dismiss("", at) })
	change(ids[2], func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.Deliver("run-1", domain.AskRouteRun, at)
	})

	waiting, err := s.Undelivered(t.Context())

	require.NoError(t, err)
	require.Equal(t, []domain.AskID{ids[0]}, askIDs(waiting))
}

func askRace(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	a, events := askOf(t, 1, "gilfoyle", sampleQuestion())
	require.NoError(t, s.AddAsk(t.Context(), a, events...))
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for range 8 {
		wg.Go(func() {
			_, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
				return cur.Respond(domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, at)
			})
			if err == nil {
				mu.Lock()
				won++
				mu.Unlock()
				return
			}
			require.ErrorIs(t, err, domain.ErrConflict)
		})
	}
	wg.Wait()

	require.Equal(t, 1, won)
	entries, err := s.After(t.Context(), 0, 20)
	require.NoError(t, err)
	require.Len(t, entries, 2)
}

func askUnknown(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	_, err := s.GetAsk(t.Context(), askIDOf(9))
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = s.UpdateAsk(t.Context(), askIDOf(9), func(cur domain.Ask) (domain.Ask, []domain.Event, error) { return cur, nil, nil })
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func askIDs(asks []domain.Ask) []domain.AskID {
	out := make([]domain.AskID, len(asks))
	for i, a := range asks {
		out[i] = a.ID()
	}
	return out
}

func askColleague(t *testing.T, newStore StoreFactory) {
	s := newStore(t)
	in := sampleQuestion()
	in.To = domain.RolePM
	a, events := askOf(t, 1, "dinesh", in)
	require.NoError(t, s.AddAsk(t.Context(), a, events...))
	other, events := askOf(t, 2, "dinesh", in)
	require.NoError(t, s.AddAsk(t.Context(), other, events...))

	handed, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.HandTo("jared", "run-9", at.Add(time.Hour))
	})
	require.NoError(t, err)
	got, err := s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.Equal(t, handed, got)
	require.Equal(t, domain.RolePM, got.To())
	require.Equal(t, domain.AskHandOff{Persona: "jared", Run: "run-9", At: at.Add(time.Hour)}, got.HandedTo())

	answered, err := s.UpdateAsk(t.Context(), a.ID(), func(cur domain.Ask) (domain.Ask, []domain.Event, error) {
		return cur.RespondAs("jared", domain.AskAnswer{Picks: []domain.AskPick{{Picked: []string{"SQLite"}}}}, at.Add(2*time.Hour))
	})
	require.NoError(t, err)
	got, err = s.GetAsk(t.Context(), a.ID())
	require.NoError(t, err)
	require.Equal(t, answered, got)
	require.Equal(t, domain.PersonaID("jared"), got.AnsweredBy())

	entries, err := s.After(t.Context(), 0, 10)
	require.NoError(t, err)
	var delivered uint64
	for _, e := range entries {
		if d, ok := e.Event.(domain.AskDelivered); ok {
			delivered = e.Seq
			require.Equal(t, domain.AskDelivered{AskID: a.ID(), RunID: "run-9", Route: domain.AskRouteColleague, Persona: "jared", At: at.Add(time.Hour)}, d)
		}
	}
	require.Equal(t, domain.PersonaID("jared"), entries[len(entries)-1].Event.(domain.AskAnswered).By)

	mine, err := s.HandedTo(t.Context(), "jared")
	require.NoError(t, err)
	require.Len(t, mine, 1)
	require.Equal(t, a.ID(), mine[0].Ask.ID())
	require.Equal(t, delivered, mine[0].Seq)
	none, err := s.HandedTo(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Empty(t, none)
}
