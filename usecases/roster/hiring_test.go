package roster_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func idle() *fakeActivity {
	return &fakeActivity{live: map[domain.PersonaID]bool{}, chatting: map[domain.PersonaID]bool{}, engaged: map[domain.PersonaID]domain.Engagement{}}
}

func hostTeam(t *testing.T) (*roster.Service, *memory.Store, *fakeActivity) {
	t.Helper()
	store := memory.NewStore()
	activity := idle()
	svc := newService(store).WithActivity(activity)
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamHost))
	return svc, store, activity
}

func idsOf(personas []domain.Persona) []string {
	out := []string{}
	for _, p := range personas {
		out = append(out, p.ID().String())
	}
	return out
}

func TestBootstrap_AFreshHostTeamSeedsTheHostAlone(t *testing.T) {
	_, store, _ := hostTeam(t)

	snap, err := store.Snapshot(t.Context())

	require.NoError(t, err)
	require.Equal(t, []string{"erlich"}, idsOf(snap.Personas))
	entries, err := store.After(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Len(t, entries, 1, "the host's creation")
}

func TestBootstrap_TheFullCastSeedsIntoAnEmptyRosterInTheShowsOrder(t *testing.T) {
	store := memory.NewStore()

	require.NoError(t, newService(store).Bootstrap(t.Context(), roster.TeamFull))

	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, idsOf(domain.Cast()), idsOf(snap.Personas))
}

func TestBootstrap_NeverRecreatesAPackPersonaThatIsMissingOrSentHome(t *testing.T) {
	svc, store, _ := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	for _, team := range []roster.Team{roster.TeamHost, roster.TeamFull} {
		require.NoError(t, svc.Bootstrap(t.Context(), team))
	}

	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{"erlich"}, idsOf(snap.Personas), "a restart hires nobody back")
	require.Equal(t, []string{"dinesh"}, idsOf(snap.Dismissed))
}

func TestBootstrap_ARosterOfNothingButTombstonesIsNotEmptyAndSeedsNothing(t *testing.T) {
	store := memory.NewStore()
	gone, _ := domain.Cast()[3].GoHome(fixedNow)
	require.NoError(t, store.Save(t.Context(), gone, gone.Created(fixedNow)))

	require.NoError(t, newService(store).Bootstrap(t.Context(), roster.TeamHost))

	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.Empty(t, snap.Personas, "no host is invented for a roster that already has rows")
	require.Equal(t, []string{"dinesh"}, idsOf(snap.Dismissed))
}

func TestHire_ACastMemberBecomesAPersonaWithTheirNameAndRole(t *testing.T) {
	svc, store, _ := hostTeam(t)

	view, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "gilfoyle"})

	require.NoError(t, err)
	require.Equal(t, roster.PersonaView{ID: "gilfoyle", Name: "Gilfoyle", Role: "reviewer", NotesEnabled: true, NotesMode: "at_once", Runtime: "claude"}, view)
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.Equal(t, []string{"erlich", "gilfoyle"}, idsOf(snap.Personas))
	last, err := store.After(t.Context(), 1, 10)
	require.NoError(t, err)
	require.Len(t, last, 1)
	created := last[0].Event.(domain.PersonaCreated)
	require.Equal(t, domain.RoleReviewer, created.Role)
}

func TestHire_AHostTemplateIsRefusedWhileSomeoneElseIsHost(t *testing.T) {
	store := memory.NewStore()
	celeste := persona(t, "celeste", "Celeste", domain.RoleHost)
	require.NoError(t, store.Save(t.Context(), celeste, celeste.Created(fixedNow)))
	svc := newService(store).WithActivity(idle())

	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "erlich"})

	require.ErrorContains(t, err, "Erlich would be a second host. Make someone else host first.")
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	requireOneHost(t, snap.Personas)
}

func TestHire_RefusesWhoIsOnTheFloorWhoIsUnknownAndAFullOffice(t *testing.T) {
	svc, _, _ := hostTeam(t)

	_, onFloor := svc.Hire(t.Context(), roster.HireInput{PersonaID: "erlich"})
	_, unknown := svc.Hire(t.Context(), roster.HireInput{PersonaID: "nobody"})
	_, invalid := svc.Hire(t.Context(), roster.HireInput{PersonaID: "Not An Id"})

	require.ErrorContains(t, onFloor, "Erlich is already on the floor.")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.ErrorIs(t, invalid, domain.ErrInvalid)
	var refused *roster.RefusedError
	require.ErrorAs(t, onFloor, &refused)

	for _, id := range []string{"richard", "jared", "dinesh", "bighead", "carla", "gabe", "gwart", "gilfoyle", "jianyang", "laurie", "russ", "laflamme", "john", "monica", "danny", "becky"} {
		_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: id})
		require.NoError(t, err, id)
	}
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = svc.Add(t.Context(), roster.AddInput{ID: "ada", Name: "Ada", Role: "pm"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "monica"})
	require.NoError(t, err)
	_, err = svc.Add(t.Context(), roster.AddInput{ID: "other", Name: "Other", Role: "pm"})
	require.NoError(t, err)

	_, full := svc.Hire(t.Context(), roster.HireInput{PersonaID: "monica"})

	require.ErrorContains(t, full, "The office has no free desk.")
}

func TestDismiss_TheTombstoneLeavesTheRosterAndStaysReadableByHistory(t *testing.T) {
	svc, store, _ := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.True(t, view.Dismissed)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list.Personas, 1)
	require.Equal(t, "Dinesh", got(t, svc, "dinesh").Name, "history can still name them")
	require.True(t, got(t, svc, "dinesh").Dismissed)
	stored, err := store.Get(t.Context(), "dinesh")
	require.NoError(t, err)
	require.Equal(t, fixedNow, stored.DismissedAt())
	events, err := store.After(t.Context(), 2, 10)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaDismissed{PersonaID: "dinesh", At: fixedNow}, events[0].Event)
}

func got(t *testing.T, svc *roster.Service, id string) roster.PersonaView {
	t.Helper()
	view, err := svc.Get(t.Context(), id)
	require.NoError(t, err)
	return view
}

func TestSendHome_RefusesOnlyTheHostAnUnknownOrSomeoneAlreadyHomeAndWaitsForABusyPerson(t *testing.T) {
	svc, store, activity := hostTeam(t)
	for _, id := range []string{"dinesh", "gabe", "carla", "gwart", "richard", "jared"} {
		_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: id})
		require.NoError(t, err)
	}
	queued, events := mustPersona(t, store, "gabe").Enqueue("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01", mustPrompt(t, "hello"), fixedNow)
	require.NoError(t, store.Save(t.Context(), queued, events...))
	activity.live["carla"] = true
	activity.engaged["gwart"] = domain.EngagementAssigned
	activity.engaged["richard"] = domain.EngagementBound
	activity.engaged["jared"] = domain.EngagementInRoom

	_, host := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "erlich"})
	var refused *roster.RefusedError
	require.ErrorAs(t, host, &refused)
	require.Equal(t, "Make another persona host first.", refused.Reason)
	_, unknown := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "nobody"})
	require.ErrorIs(t, unknown, domain.ErrNotFound)

	for id, waits := range map[string]bool{"gabe": true, "carla": true, "jared": true, "gwart": false, "richard": false, "dinesh": false} {
		view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: id})
		require.NoError(t, err, id)
		require.Equal(t, waits, view.GoingHome, id)
		require.Equal(t, !waits, view.Dismissed, "%s: an unfinished task or a war room agreement waits for them at home", id)
	}
	_, again := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.ErrorContains(t, again, "Dinesh has already been sent home.")
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"dinesh", "gwart", "richard"}, idsOf(snap.Dismissed))
	requireOneHost(t, snap.Personas)
}

func TestDismiss_HoldsTheRunSlotWhileItWritesSoARunCannotStartBetween(t *testing.T) {
	svc, _, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.Equal(t, []domain.PersonaID{"dinesh"}, activity.holding)
}

func TestHire_ASentHomePersonaComesBackWithTheirNameMemoryAndRole(t *testing.T) {
	svc, store, _ := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.Rename(t.Context(), roster.RenameInput{PersonaID: "dinesh", Name: "Dinesh C."})
	require.NoError(t, err)
	session := domain.SessionID("0b1d6a2e-3c4f-4b5a-8c7d-9e0f1a2b3c4d")
	talking, events, err := mustPersona(t, store, "dinesh").StartConversation(session, fixedNow)
	require.NoError(t, err)
	require.NoError(t, store.Save(t.Context(), talking, events...))
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	view, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.False(t, view.Dismissed)
	require.Equal(t, "Dinesh C.", view.Name)
	back := mustPersona(t, store, "dinesh")
	require.Equal(t, session, back.Conversation())
	require.Equal(t, domain.RoleBuilder, back.Role())
	last, err := store.After(t.Context(), 5, 10)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaRehired{PersonaID: "dinesh", Name: back.Name(), Role: domain.RoleBuilder, At: fixedNow}, last[len(last)-1].Event)
}

func TestHire_TellsTheArrivalHooksSoWaitingWorkStartsWithNoOtherTrigger(t *testing.T) {
	store := memory.NewStore()
	arrivals := 0
	svc := newService(store).WithActivity(idle()).OnArrival(func() { arrivals++ })
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamHost))

	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, refused := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.Error(t, refused)

	require.Equal(t, 2, arrivals, "a hire and a return, not a dismissal or a refusal")
}

func TestAdd_ATombstonesIdStaysReserved(t *testing.T) {
	svc, _, _ := hostTeam(t)
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})
	require.NoError(t, err)

	_, err = svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Someone Else", Role: "pm"})

	require.ErrorContains(t, err, "There is already a persona with that id.")
	back, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "celeste"})
	require.NoError(t, err)
	require.Equal(t, "Celeste", back.Name, "a persona the owner added can be sent home and hired back too")
}

func TestHireList_NamesTheCastNotYetHiredThenTheTombstonesInTheShowsOrder(t *testing.T) {
	svc, _, _ := hostTeam(t)
	for _, id := range []string{"monica", "dinesh", "gilfoyle"} {
		_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: id})
		require.NoError(t, err)
	}
	for _, id := range []string{"monica", "dinesh"} {
		_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: id})
		require.NoError(t, err)
	}

	list, err := svc.List(t.Context())

	require.NoError(t, err)
	var names []string
	for _, h := range list.Hirable {
		names = append(names, h.ID)
		if h.ID == "dinesh" || h.ID == "monica" {
			require.True(t, h.Dismissed, h.ID)
		} else {
			require.False(t, h.Dismissed, h.ID)
		}
	}
	require.Equal(t, []string{"richard", "jared", "bighead", "carla", "gabe", "gwart", "jianyang", "laurie", "russ", "laflamme", "john", "danny", "becky", "dinesh", "monica"}, names)
	require.Equal(t, []string{"erlich", "gilfoyle"}, idsOf(personasOf(list)))
}

func personasOf(list roster.RosterView) []domain.Persona {
	var out []domain.Persona
	for _, p := range list.Personas {
		out = append(out, persona2(p))
	}
	return out
}

func persona2(v roster.PersonaView) domain.Persona {
	name, _ := domain.ParseName(v.Name)
	return domain.NewPersona(domain.PersonaID(v.ID), name, domain.Role(v.Role))
}

func mustPersona(t *testing.T, store *memory.Store, id string) domain.Persona {
	t.Helper()
	p, err := store.Get(t.Context(), domain.PersonaID(id))
	require.NoError(t, err)
	return p
}

func mustPrompt(t *testing.T, text string) domain.Prompt {
	t.Helper()
	p, err := domain.ParsePrompt(text)
	require.NoError(t, err)
	return p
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

func TestDismissed_RenamingAndEditingATombstoneIsHarmlessAndNeverBringsThemBack(t *testing.T) {
	svc, store, _ := hostTeam(t)
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})
	require.NoError(t, err)

	_, err = svc.Rename(t.Context(), roster.RenameInput{PersonaID: "celeste", Name: "Celeste B."})
	require.NoError(t, err)
	_, err = svc.SetBrief(t.Context(), "celeste", "Be brief.")
	require.NoError(t, err)

	gone := mustPersona(t, store, "celeste")
	require.True(t, gone.Dismissed(), "none of these puts them back on the floor")
	require.Equal(t, "Celeste B.", gone.Name().String())
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	require.NotContains(t, idsOf(snap.Personas), "celeste")
}
