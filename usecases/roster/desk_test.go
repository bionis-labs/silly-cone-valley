package roster_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func desk(id string) *string { return &id }

func hire(t *testing.T, svc *roster.Service, id string, at *string) roster.PersonaView {
	t.Helper()
	view, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: id, Desk: at})
	require.NoError(t, err)
	return view
}

func desksOf(t *testing.T, store *memory.Store) map[string]string {
	t.Helper()
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	out := map[string]string{}
	for _, p := range snap.Personas {
		out[p.ID().String()] = p.Desk().String()
	}
	return out
}

func deskEvents(t *testing.T, store *memory.Store) []domain.PersonaDeskSet {
	t.Helper()
	entries, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var out []domain.PersonaDeskSet
	for _, e := range entries {
		if set, ok := e.Event.(domain.PersonaDeskSet); ok {
			out = append(out, set)
		}
	}
	return out
}

func seatsOf(t *testing.T, store *memory.Store) map[domain.PersonaID]domain.DeskID {
	t.Helper()
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	return domain.AssignDesks(snap.Personas)
}

func TestSetDesk_PinsAPersonaToAFreeDeskAndWritesOneEvent(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", nil)

	view, err := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("fife")})

	require.NoError(t, err)
	require.Equal(t, "fife", view.Desk)
	require.Equal(t, "fife", desksOf(t, store)["dinesh"])
	require.Equal(t, []domain.PersonaDeskSet{{PersonaID: "dinesh", To: "fife", At: fixedNow}}, deskEvents(t, store))
	require.Equal(t, domain.DeskID("fife"), seatsOf(t, store)["dinesh"])
}

func TestSetDesk_ClearsToAutomaticAndARepeatIsRefusedWithoutAnEvent(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", desk("fife"))
	before := len(deskEvents(t, store))

	_, again := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("fife")})
	cleared, err := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh"})
	_, clearedAgain := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh"})

	var refused *roster.RefusedError
	require.ErrorAs(t, again, &refused)
	require.Equal(t, "Dinesh already has that desk.", refused.Reason)
	require.NoError(t, err)
	require.Equal(t, "", cleared.Desk)
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), seatsOf(t, store)["dinesh"], "automatic puts them back at their own desk")
	require.ErrorContains(t, clearedAgain, "Dinesh already has an automatic desk.")
	require.Len(t, deskEvents(t, store), before+1, "only the clear wrote an event")
}

func TestSetDesk_RefusesEachBadCaseWithItsSentenceAndChangesNothing(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", nil)
	hire(t, svc, "jared", nil)
	hire(t, svc, "gabe", nil)
	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "gabe"})
	require.NoError(t, err)
	before := desksOf(t, store)

	cases := []struct {
		name    string
		in      roster.SetDeskInput
		message string
	}{
		{"the host desk for someone else", roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("pitch-deck")}, "That is the host's desk."},
		{"the host moved", roster.SetDeskInput{PersonaID: "erlich", Desk: desk("fife")}, "The host sits at the host desk."},
		{"a desk another persona holds", roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("stealth-garage-1-2")}, "Jared sits there. Swap with them instead."},
		{"a persona who is not on the floor", roster.SetDeskInput{PersonaID: "gabe", Desk: desk("fife")}, "Gabe was sent home."},
	}
	for _, c := range cases {
		_, err := svc.SetDesk(t.Context(), c.in)
		var refused *roster.RefusedError
		require.ErrorAs(t, err, &refused, c.name)
		require.Equal(t, c.message, refused.Reason, c.name)
	}
	_, unknownDesk := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("stealth-garage-9-9")})
	require.ErrorIs(t, unknownDesk, domain.ErrInvalid)
	_, unknownPersona := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "nobody", Desk: desk("fife")})
	require.ErrorIs(t, unknownPersona, domain.ErrNotFound)
	require.Equal(t, before, desksOf(t, store))
	require.Empty(t, deskEvents(t, store))
}

func TestSetDesk_IsAllowedWhileThePersonaWorks(t *testing.T) {
	svc, _, activity := hostTeam(t)
	hire(t, svc, "dinesh", nil)
	activity.live["dinesh"] = true
	activity.engaged["dinesh"] = domain.EngagementAssigned

	view, err := svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: "dinesh", Desk: desk("fife")})

	require.NoError(t, err)
	require.Equal(t, "fife", view.Desk)
}

func TestSetDesk_ConcurrentCallsForOneDeskLetExactlyOnePersonaHaveIt(t *testing.T) {
	svc, store, _ := hostTeam(t)
	for _, id := range []string{"dinesh", "jared", "gabe", "carla", "russ"} {
		hire(t, svc, id, nil)
	}
	ids := []string{"dinesh", "jared", "gabe", "carla", "russ"}
	errs := make([]error, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			_, errs[i] = svc.SetDesk(t.Context(), roster.SetDeskInput{PersonaID: id, Desk: desk("fife")})
		})
	}
	wg.Wait()

	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		}
	}
	require.Equal(t, 1, won)
	holders := 0
	for _, d := range desksOf(t, store) {
		if d == "fife" {
			holders++
		}
	}
	require.Equal(t, 1, holders)
}

func TestSwapDesks_ExchangesTheCurrentDesksOfTwoAutomaticPersonasAndLeavesBothExplicit(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", nil)
	hire(t, svc, "jared", nil)

	views, err := svc.SwapDesks(t.Context(), roster.SwapDesksInput{A: "dinesh", B: "jared"})

	require.NoError(t, err)
	require.Equal(t, "stealth-garage-1-2", views[0].Desk)
	require.Equal(t, "stealth-garage-1-1", views[1].Desk)
	require.Equal(t, "stealth-garage-1-2", desksOf(t, store)["dinesh"])
	require.Equal(t, "stealth-garage-1-1", desksOf(t, store)["jared"])
	require.Equal(t, []domain.PersonaDeskSet{
		{PersonaID: "dinesh", To: "stealth-garage-1-2", At: fixedNow},
		{PersonaID: "jared", To: "stealth-garage-1-1", At: fixedNow},
	}, deskEvents(t, store), "both writes in one transaction")
}

func TestSwapDesks_ExchangesAnExplicitDeskWithAnAutomaticOne(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", desk("fife"))
	hire(t, svc, "jared", nil)

	_, err := svc.SwapDesks(t.Context(), roster.SwapDesksInput{A: "jared", B: "dinesh"})

	require.NoError(t, err)
	require.Equal(t, "fife", desksOf(t, store)["jared"])
	require.Equal(t, "stealth-garage-1-2", desksOf(t, store)["dinesh"])
}

func TestSwapDesks_RefusesTheHostATombstoneOneselfAndUnknownsAndTheWholeCallFails(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", nil)
	hire(t, svc, "gabe", nil)
	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "gabe"})
	require.NoError(t, err)
	before := desksOf(t, store)

	for _, c := range []struct {
		name string
		in   roster.SwapDesksInput
		want string
	}{
		{"the host first", roster.SwapDesksInput{A: "erlich", B: "dinesh"}, "The host sits at the host desk."},
		{"the host second", roster.SwapDesksInput{A: "dinesh", B: "erlich"}, "The host sits at the host desk."},
		{"a tombstone", roster.SwapDesksInput{A: "dinesh", B: "gabe"}, "Gabe was sent home."},
		{"oneself", roster.SwapDesksInput{A: "dinesh", B: "dinesh"}, "Pick two different people to swap."},
	} {
		_, err := svc.SwapDesks(t.Context(), c.in)
		var refused *roster.RefusedError
		require.ErrorAs(t, err, &refused, c.name)
		require.Equal(t, c.want, refused.Reason, c.name)
	}
	_, err = svc.SwapDesks(t.Context(), roster.SwapDesksInput{A: "dinesh", B: "nobody"})
	require.ErrorIs(t, err, domain.ErrNotFound)
	require.Equal(t, before, desksOf(t, store), "no side of a refused swap moved")
	require.Empty(t, deskEvents(t, store))
}

func TestHire_WithADeskSeatsThemInTheSameTransactionAndRefusesTheSameCasesAsSetDesk(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", nil)

	view := hire(t, svc, "jared", desk("bansuri"))
	_, host := svc.Hire(t.Context(), roster.HireInput{PersonaID: "gabe", Desk: desk("pitch-deck")})
	_, taken := svc.Hire(t.Context(), roster.HireInput{PersonaID: "gabe", Desk: desk("stealth-garage-1-1")})
	_, unknown := svc.Hire(t.Context(), roster.HireInput{PersonaID: "gabe", Desk: desk("nowhere")})

	require.Equal(t, "bansuri", view.Desk)
	require.Equal(t, "bansuri", desksOf(t, store)["jared"])
	require.ErrorContains(t, host, "That is the host's desk.")
	require.ErrorContains(t, taken, "Dinesh sits there. Pick a free desk.")
	require.ErrorIs(t, unknown, domain.ErrInvalid)
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.NotContains(t, idsOf(snap.Personas), "gabe", "a refused hire hires nobody")
	entries, err := store.After(t.Context(), 0, 1000)
	require.NoError(t, err)
	var jared []string
	for _, e := range entries {
		switch e := e.Event.(type) {
		case domain.PersonaCreated:
			if e.PersonaID == "jared" {
				jared = append(jared, "created")
			}
		case domain.PersonaDeskSet:
			jared = append(jared, "desk")
		}
	}
	require.Equal(t, []string{"created", "desk"}, jared)
}

func TestHire_ARehireTakesTheDeskAndABareRehireIsAutomatic(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", desk("fife"))
	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	back := hire(t, svc, "dinesh", nil)
	require.Equal(t, "", back.Desk, "a tombstone holds no desk")
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), seatsOf(t, store)["dinesh"])
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	pinned := hire(t, svc, "dinesh", desk("bansuri"))
	require.Equal(t, "bansuri", pinned.Desk)
	require.Equal(t, "bansuri", desksOf(t, store)["dinesh"])
}

func TestSendHome_ClearsTheDeskSoTheDeskIsFreeAgain(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", desk("fife"))

	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	hire(t, svc, "jared", desk("fife"))

	require.Equal(t, "fife", desksOf(t, store)["jared"])
	gone, err := store.Get(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), gone.Desk())
}

func TestMakeHost_ClearsTheNewHostsDeskAndTheOldHostLandsOnTheNextFreeDesk(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "richard", desk("stealth-garage-3-4"))

	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "richard", OldHostRole: "architect"})

	require.NoError(t, err)
	got, err := store.Get(t.Context(), "richard")
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), got.Desk())
	seats := seatsOf(t, store)
	require.Equal(t, domain.HostDesk, seats["richard"])
	require.Equal(t, domain.DeskID("stealth-garage-3-4"), seats["erlich"], "the old host takes the spare desk")
	require.Contains(t, deskEvents(t, store), domain.PersonaDeskSet{PersonaID: "richard", From: "stealth-garage-3-4", At: fixedNow})
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	hosts := 0
	for _, p := range snap.Personas {
		if p.Role() == domain.RoleHost {
			hosts++
		}
	}
	require.Equal(t, 1, hosts)
}

func TestTheStoresRefuseTwoPersonasOnOneExplicitDesk(t *testing.T) {
	svc, store, _ := hostTeam(t)
	hire(t, svc, "dinesh", desk("fife"))
	jared := hire(t, svc, "jared", nil)
	require.Equal(t, "", jared.Desk)

	_, err := store.UpdatePersona(t.Context(), "jared", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.SetDesk("fife", fixedNow)
		return next, events, nil
	})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.Equal(t, "", desksOf(t, store)["jared"])
}
