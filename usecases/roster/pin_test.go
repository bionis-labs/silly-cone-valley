package roster_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func seatMap(t *testing.T, store *memory.Store) map[domain.PersonaID]domain.DeskID {
	t.Helper()
	return seatsOf(t, store)
}

func requireBystandersStayed(t *testing.T, before, after map[domain.PersonaID]domain.DeskID, named ...domain.PersonaID) {
	t.Helper()
	for id, desk := range before {
		if slices.Contains(named, id) {
			continue
		}
		if gone, still := after[id]; still {
			require.Equal(t, desk, gone, "%s did not move", id)
		}
	}
	seen := map[domain.DeskID]domain.PersonaID{}
	for id, desk := range after {
		require.NotContains(t, seen, desk, "%s and %s share a desk", id, seen[desk])
		seen[desk] = id
	}
}

func crowd(t *testing.T) (*roster.Service, *memory.Store, *fakeActivity) {
	t.Helper()
	svc, store, activity := hostTeam(t)
	for _, id := range []string{"celeste", "hedy", "ada", "grace"} {
		_, err := svc.Add(t.Context(), roster.AddInput{ID: id, Name: strings.ToUpper(id[:1]) + id[1:], Role: "pm"})
		require.NoError(t, err)
	}
	return svc, store, activity
}

func TestHire_NeverWinsAPackPersonasOwnDeskBackFromSomeoneSittingThere(t *testing.T) {
	svc, store, _ := crowd(t)
	before := seatMap(t, store)
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), before["ada"], "an automatic guest sits on Dinesh's absent desk")

	_, asked := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh", Desk: desk("stealth-garage-1-1")})
	hire(t, svc, "dinesh", nil)

	var refused *roster.RefusedError
	require.ErrorAs(t, asked, &refused)
	require.Equal(t, "Ada sits there. Pick a free desk.", refused.Reason)
	after := seatMap(t, store)
	requireBystandersStayed(t, before, after, "dinesh")
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), after["ada"])
	require.NotEqual(t, domain.DeskID("stealth-garage-1-1"), after["dinesh"], "the automatic path puts him elsewhere, as the explicit one refuses")
	require.NotEmpty(t, after["dinesh"])
	pinned, err := store.Get(t.Context(), "ada")
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), pinned.Desk(), "the bystander was pinned in the same write")
}

func TestHire_ThePinsComeFirstInTheEventsAndShareOneWriteWithTheHire(t *testing.T) {
	svc, store, _ := crowd(t)
	start, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)

	hire(t, svc, "dinesh", nil)

	entries, err := store.After(t.Context(), uint64(len(start)), 1000)
	require.NoError(t, err)
	var kinds []string
	for _, e := range entries {
		kinds = append(kinds, e.Event.EventName())
	}
	require.Equal(t, []string{"persona.desk_set", "persona.desk_set", "persona.created"}, kinds, "pins for Ada and Grace, then the hire")
	require.Equal(t, domain.PersonaDeskSet{PersonaID: "ada", To: "stealth-garage-1-1", At: fixedNow}, entries[0].Event)
}

func TestEveryCommandLeavesEveryBystandersSeatWhereItWas(t *testing.T) {
	type step struct {
		name  string
		named []domain.PersonaID
		run   func(*roster.Service) error
	}
	steps := []step{
		{"hire", []domain.PersonaID{"dinesh"}, func(s *roster.Service) error {
			_, err := s.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
			return err
		}},
		{"hire with a desk", []domain.PersonaID{"jared"}, func(s *roster.Service) error {
			_, err := s.Hire(t.Context(), roster.HireInput{PersonaID: "jared", Desk: desk("fife")})
			return err
		}},
		{"add", []domain.PersonaID{"newcomer"}, func(s *roster.Service) error {
			_, err := s.Add(t.Context(), roster.AddInput{ID: "newcomer", Name: "Newcomer", Role: "qa"})
			return err
		}},
		{"set desk", []domain.PersonaID{"ada"}, func(s *roster.Service) error {
			_, err := s.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "ada", Desk: desk("bansuri")})
			return err
		}},
		{"clear desk", []domain.PersonaID{"ada"}, func(s *roster.Service) error {
			_, err := s.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "ada"})
			return err
		}},
		{"swap", []domain.PersonaID{"grace", "celeste"}, func(s *roster.Service) error {
			_, err := s.SwapDesks(t.Context(), roster.SwapDesksInput{A: "grace", B: "celeste"})
			return err
		}},
		{"send home", []domain.PersonaID{"celeste"}, func(s *roster.Service) error {
			_, err := s.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})
			return err
		}},
		{"make host", []domain.PersonaID{"grace", "erlich"}, func(s *roster.Service) error {
			_, err := s.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "grace", OldHostRole: "pm"})
			return err
		}},
		{"rehire", []domain.PersonaID{"celeste"}, func(s *roster.Service) error {
			_, err := s.Hire(t.Context(), roster.HireInput{PersonaID: "celeste"})
			return err
		}},
	}
	svc, store, _ := crowd(t)
	for _, s := range steps {
		before := seatMap(t, store)

		require.NoError(t, s.run(svc), s.name)

		after := seatMap(t, store)
		requireBystandersStayed(t, before, after, s.named...)
		for _, id := range s.named {
			if _, onFloor := after[id]; s.name != "send home" {
				require.True(t, onFloor, "%s: %s has a desk", s.name, id)
			}
		}
	}
}

func TestSetDesk_AFreedDeskIsNotTakenByAnAutomaticPersonaWhoWasSittingElsewhere(t *testing.T) {
	svc, store, _ := crowd(t)
	before := seatMap(t, store)

	_, err := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "celeste", Desk: desk("fife")})

	require.NoError(t, err)
	after := seatMap(t, store)
	require.Equal(t, domain.DeskID("fife"), after["celeste"])
	requireBystandersStayed(t, before, after, "celeste")
	require.Equal(t, before["ada"], after["ada"], "Ada did not slide into Celeste's old desk")
}

func TestSendHome_ThePeopleBehindDoNotSlideUp(t *testing.T) {
	svc, store, _ := crowd(t)
	before := seatMap(t, store)

	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})

	require.NoError(t, err)
	after := seatMap(t, store)
	require.NotContains(t, after, domain.PersonaID("celeste"))
	requireBystandersStayed(t, before, after, "celeste")
}

func TestMakeHost_TheDemotedHostLandsOnTheNextFreeDeskAndNobodyElseMoves(t *testing.T) {
	svc, store, _ := crowd(t)
	hire(t, svc, "richard", nil)
	before := seatMap(t, store)

	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "richard", OldHostRole: "architect"})

	require.NoError(t, err)
	after := seatMap(t, store)
	require.Equal(t, domain.HostDesk, after["richard"])
	requireBystandersStayed(t, before, after, "richard", "erlich")
	require.NotContains(t, []domain.DeskID{before["celeste"], before["ada"], before["grace"]}, after["erlich"], "the old host took a free desk")
}

func TestCommands_PropertyNoBystanderEverMovesOverRandomSequences(t *testing.T) {
	cast := []string{"dinesh", "jared", "richard", "gabe", "gilfoyle", "laurie", "monica", "john", "russ", "carla", "bighead", "gwart", "jianyang", "laflamme"}
	for seed := range uint64(25) {
		rng := rand.New(rand.NewPCG(seed, seed*7+1))
		svc, store, _ := hostTeam(t)
		guests := 0
		for step := range 40 {
			snap, err := store.Snapshot(t.Context())
			require.NoError(t, err)
			before := domain.AssignDesks(snap.Personas)
			floor := idsOf(snap.Personas)
			others := slices.DeleteFunc(slices.Clone(floor), func(id string) bool { return id == "erlich" || id == currentHost(snap.Personas) })
			pick := func() string { return others[rng.IntN(len(others))] }
			var named []domain.PersonaID
			var err2 error
			label := fmt.Sprintf("seed %d step %d", seed, step)
			switch roll := rng.IntN(7); {
			case roll == 0 && len(floor) < domain.MaxPersonas:
				id := cast[rng.IntN(len(cast))]
				named = []domain.PersonaID{domain.PersonaID(id)}
				var at *string
				if rng.IntN(3) == 0 {
					d := domain.Desks()[rng.IntN(domain.MaxPersonas)].String()
					at = &d
				}
				_, err2 = svc.Hire(t.Context(), roster.HireInput{PersonaID: id, Desk: at})
			case roll == 1 && len(floor) < domain.MaxPersonas:
				guests++
				id := fmt.Sprintf("guest-%d", guests)
				named = []domain.PersonaID{domain.PersonaID(id)}
				_, err2 = svc.Add(t.Context(), roster.AddInput{ID: id, Name: id, Role: "qa"})
			case roll == 2 && len(others) > 0:
				id := pick()
				named = []domain.PersonaID{domain.PersonaID(id)}
				_, err2 = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: id})
			case roll == 3 && len(others) > 0:
				id := pick()
				named = []domain.PersonaID{domain.PersonaID(id)}
				var at *string
				if rng.IntN(4) != 0 {
					d := domain.Desks()[rng.IntN(domain.MaxPersonas)].String()
					at = &d
				}
				_, err2 = svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: id, Desk: at})
			case roll == 4 && len(others) > 1:
				a, b := pick(), pick()
				named = []domain.PersonaID{domain.PersonaID(a), domain.PersonaID(b)}
				_, err2 = svc.SwapDesks(t.Context(), roster.SwapDesksInput{A: a, B: b})
			case roll == 5 && len(others) > 0:
				id := pick()
				named = []domain.PersonaID{domain.PersonaID(id), domain.PersonaID(currentHost(snap.Personas))}
				_, err2 = svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: id, OldHostRole: "pm"})
			default:
				continue
			}
			if err2 != nil {
				continue
			}
			after, err := store.Snapshot(t.Context())
			require.NoError(t, err)
			seats := domain.AssignDesks(after.Personas)
			for id, desk := range before {
				if slices.Contains(named, id) {
					continue
				}
				if _, still := seats[id]; still {
					require.Equal(t, desk, seats[id], "%s: %s did not move", label, id)
				}
			}
			require.Len(t, seats, len(after.Personas), "%s: everyone has a desk", label)
			held := map[domain.DeskID]bool{}
			for _, desk := range seats {
				require.False(t, held[desk], label)
				held[desk] = true
			}
		}
	}
}

func currentHost(floor []domain.Persona) string {
	host, _ := domain.HostOf(floor)
	return host.ID().String()
}
