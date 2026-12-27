package roster_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type fakeActivity struct {
	live       map[domain.PersonaID]bool
	chatting   map[domain.PersonaID]bool
	engaged    map[domain.PersonaID]domain.Engagement
	planning   bool
	ran        int
	holding    []domain.PersonaID
	stopped    []domain.PersonaID
	whileIdle  func(id domain.PersonaID)
	engagedErr error
}

func (a *fakeActivity) WhileIdle(_ context.Context, ids []domain.PersonaID, do func() error) (bool, error) {
	for _, id := range ids {
		if a.chatting[id] {
			delete(a.chatting, id)
			a.stopped = append(a.stopped, id)
		}
	}
	if slices.ContainsFunc(ids, func(id domain.PersonaID) bool { return a.live[id] }) {
		return false, nil
	}
	a.holding = append(a.holding, ids...)
	if a.whileIdle != nil {
		for _, id := range ids {
			a.whileIdle(id)
		}
	}
	return true, do()
}

func (a *fakeActivity) Working(_ context.Context, id domain.PersonaID) (bool, error) {
	return a.live[id], nil
}

func (a *fakeActivity) EngagementOf(_ context.Context, id domain.PersonaID) (domain.Engagement, error) {
	return a.engaged[id], a.engagedErr
}

func (a *fakeActivity) WhileNotPlanning(_ context.Context, do func() error) (bool, error) {
	if a.planning {
		return false, nil
	}
	a.ran++
	return true, do()
}

func teamService(t *testing.T) (*roster.Service, *memory.Store, *fakeActivity) {
	t.Helper()
	store := memory.NewStore()
	activity := &fakeActivity{live: map[domain.PersonaID]bool{}, chatting: map[domain.PersonaID]bool{}, engaged: map[domain.PersonaID]domain.Engagement{}}
	svc := newService(store).WithActivity(activity)
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm", Brief: "Plain words."})
	require.NoError(t, err)
	return svc, store, activity
}

func hostsOf(t *testing.T, store *memory.Store) []string {
	t.Helper()
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	var hosts []string
	for _, p := range snap.Personas {
		if p.Role() == domain.RoleHost {
			hosts = append(hosts, p.ID().String())
		}
	}
	require.Len(t, hosts, 1, "exactly one persona holds the host role")
	return hosts
}

func TestAdd_WritesACreatedEventWithTheBrief(t *testing.T) {
	_, store, _ := teamService(t)

	entries, err := store.After(t.Context(), 17, 10)

	require.NoError(t, err)
	require.Len(t, entries, 1)
	created := entries[0].Event.(domain.PersonaCreated)
	require.Equal(t, "Plain words.", created.Brief.String())
}

func TestAdd_ReportsTheRefusalAsASentence(t *testing.T) {
	svc, _, _ := teamService(t)
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "ada", Name: "Ada", Role: "pm"})
	require.NoError(t, err)

	_, err = svc.Add(t.Context(), roster.AddInput{ID: "other", Name: "Other", Role: "pm"})

	var refused *roster.RefusedError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, "The office has no free desk.", refused.Reason)
	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestMakeHost_LeavesExactlyOneHostAndWritesTwoRoleEvents(t *testing.T) {
	svc, store, _ := teamService(t)

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste", OldHostRole: "qa"})

	require.NoError(t, err)
	require.Equal(t, []string{"celeste"}, hostsOf(t, store))
	require.Equal(t, "qa", change.OldHost.Role)
	entries, err := store.After(t.Context(), 18, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2)
	require.IsType(t, domain.PersonaRoleChanged{}, entries[0].Event)
	require.IsType(t, domain.PersonaRoleChanged{}, entries[1].Event)
}

func TestMakeHost_WaitsForEachKindOfBusyHostAndTheSwapHappensWhenTheHostIsFree(t *testing.T) {
	text, err := domain.ParsePrompt("hello")
	require.NoError(t, err)
	tests := []struct {
		name    string
		prepare func(*testing.T, *memory.Store, *fakeActivity)
		free    func(*testing.T, *memory.Store, *fakeActivity)
	}{
		{"a live run", func(_ *testing.T, _ *memory.Store, a *fakeActivity) { a.live["erlich"] = true }, func(_ *testing.T, _ *memory.Store, a *fakeActivity) { a.live["erlich"] = false }},
		{"a queued message", func(t *testing.T, s *memory.Store, _ *fakeActivity) {
			_, err := s.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
				next, events := p.Enqueue("11111111-1111-4111-8111-111111111111", text, fixedNow)
				return next, events, nil
			})
			require.NoError(t, err)
		}, func(t *testing.T, s *memory.Store, _ *fakeActivity) {
			_, err := s.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
				return p.Deliver("11111111-1111-4111-8111-111111111111", "run-1", fixedNow)
			})
			require.NoError(t, err)
		}},
		{"a goal planning or held", func(_ *testing.T, _ *memory.Store, a *fakeActivity) { a.planning = true }, func(_ *testing.T, _ *memory.Store, a *fakeActivity) { a.planning = false }},
		{"an open war room they moderate", func(_ *testing.T, _ *memory.Store, a *fakeActivity) {
			a.engaged["erlich"] = domain.EngagementModerating
		}, func(_ *testing.T, _ *memory.Store, a *fakeActivity) { delete(a.engaged, "erlich") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, store, activity := teamService(t)
			tt.prepare(t, store, activity)

			change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

			require.NoError(t, err)
			require.Equal(t, []string{"Erlich"}, change.WaitingFor)
			require.Equal(t, "pm", change.NewHost.HostSwapRole)
			require.Equal(t, []string{"erlich"}, hostsOf(t, store))
			svc.Settle(t.Context())
			require.Equal(t, []string{"erlich"}, hostsOf(t, store), "still busy, so it still waits")

			tt.free(t, store, activity)
			svc.Settle(t.Context())
			svc.Settle(t.Context())

			require.Equal(t, []string{"celeste"}, hostsOf(t, store))
			_, pending := mustPersona(t, store, "celeste").HostSwap()
			require.False(t, pending)
			require.Equal(t, domain.RolePM, mustPersona(t, store, "erlich").Role())
		})
	}
}

func TestMakeHost_NamesTheHostByTheirCurrentNameInWhoTheSwapWaitsFor(t *testing.T) {
	svc, store, activity := teamService(t)
	renamed, err := domain.ParseName("Erlich B.")
	require.NoError(t, err)
	_, err = store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		next, events := p.Rename(renamed, fixedNow)
		return next, events, nil
	})
	require.NoError(t, err)
	activity.planning = true
	activity.engaged["celeste"] = domain.EngagementAssigned

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.Equal(t, []string{"Erlich B.", "Celeste"}, change.WaitingFor)
}

func TestMakeHost_RefusesTheSittingHostAnUnknownPersonaAndABadRole(t *testing.T) {
	svc, _, _ := teamService(t)

	_, already := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "erlich"})
	_, unknown := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "nobody"})
	_, hostRole := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste", OldHostRole: "host"})

	require.ErrorContains(t, already, "Erlich is already the host.")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.ErrorIs(t, hostRole, domain.ErrInvalid)
}

func TestMakeHost_WithoutAnActivitySourceFailsInsteadOfSwappingBlind(t *testing.T) {
	store := memory.NewStore()
	svc := newService(store)
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "celeste", Name: "Celeste", Role: "pm"})
	require.NoError(t, err)

	_, err = svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.Error(t, err)
	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
}

func TestSetBrief_IsForEveryPersona(t *testing.T) {
	svc, _, _ := teamService(t)

	view, err := svc.SetBrief(t.Context(), "celeste", "New.")
	require.NoError(t, err)
	require.Equal(t, "New.", view.Brief)
	pack, err := svc.SetBrief(t.Context(), "richard", "Keep the plan short.")
	require.NoError(t, err)
	require.Equal(t, "Keep the plan short.", pack.Brief)
}

func skyLook() *domain.LookParts {
	return &domain.LookParts{Skin: "#F0D6C2", Hair: "#8FB4D9", Style: "long", Shirt: "#eef1f8", Accessories: []string{"headset", "freckles"}}
}

func TestSetLook_StoresTheLookWritesOneEventAndTheViewCarriesIt(t *testing.T) {
	svc, store, _ := teamService(t)

	view, err := svc.SetLook(t.Context(), "celeste", skyLook())

	require.NoError(t, err)
	require.Equal(t, "#f0d6c2", view.Look.Parts().Skin)
	list, err := svc.List(t.Context())
	require.NoError(t, err)
	var celeste roster.PersonaView
	for _, p := range list.Personas {
		if p.ID == "celeste" {
			celeste = p
		}
	}
	require.Equal(t, []string{"headset", "freckles"}, celeste.Look.Parts().Accessories)
	entries, err := store.After(t.Context(), 17, 10)
	require.NoError(t, err)
	require.Len(t, entries, 2, "the creation and the look")
	require.IsType(t, domain.PersonaLookSet{}, entries[1].Event)
}

func TestSetLook_ANullLookClearsItAndSettingTheSameLookTwiceWritesOnce(t *testing.T) {
	svc, store, _ := teamService(t)
	_, err := svc.SetLook(t.Context(), "celeste", skyLook())
	require.NoError(t, err)
	_, err = svc.SetLook(t.Context(), "celeste", skyLook())
	require.NoError(t, err)

	cleared, err := svc.SetLook(t.Context(), "celeste", nil)

	require.NoError(t, err)
	require.True(t, cleared.Look.IsZero())
	entries, err := store.After(t.Context(), 17, 10)
	require.NoError(t, err)
	require.Len(t, entries, 3, "creation, look, cleared")
}

func TestSetLook_DressesAPackPersonaAndTheHostAndAnEmptyLookReturnsToTheShow(t *testing.T) {
	svc, store, _ := teamService(t)

	for _, id := range []string{"richard", "erlich"} {
		view, err := svc.SetLook(t.Context(), id, skyLook())
		require.NoError(t, err, id)
		require.Equal(t, "#f0d6c2", view.Look.Parts().Skin, id)
		require.False(t, view.Custom, id)
		back, err := svc.SetLook(t.Context(), id, nil)
		require.NoError(t, err, id)
		require.True(t, back.Look.IsZero(), id)
	}
	entries, err := store.After(t.Context(), 17, 10)
	require.NoError(t, err)
	require.Len(t, entries, 5, "creation and two looks and two clears")
}

func TestSetLook_NamesTheFieldThatIsWrongAndRefusesAnUnknownPersona(t *testing.T) {
	svc, _, _ := teamService(t)

	_, unknown := svc.SetLook(t.Context(), "nobody", skyLook())
	bad := skyLook()
	bad.Hair = "blue"
	_, invalid := svc.SetLook(t.Context(), "richard", bad)
	worn := skyLook()
	worn.Outfit = "tuxedo"
	_, stale := svc.SetLook(t.Context(), "richard", worn)

	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.ErrorIs(t, invalid, domain.ErrInvalid)
	require.ErrorContains(t, invalid, "Hair colour must look like #aabbcc.")
	require.ErrorIs(t, stale, domain.ErrInvalid, "a piece the figure does not have is refused for the show's people too")
}

func TestMakeHost_TheOldHostTakesTheIncomingPersonasRoleByDefaultSoMakeHostOnThemUndoesIt(t *testing.T) {
	svc, store, _ := teamService(t)

	first, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	require.Equal(t, "pm", first.OldHost.Role)
	back, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "erlich"})

	require.NoError(t, err)
	require.Equal(t, "pm", back.OldHost.Role)
	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
	celeste, err := store.Get(t.Context(), "celeste")
	require.NoError(t, err)
	require.Equal(t, domain.RolePM, celeste.Role())
}

func TestMakeHost_ARoleThatWouldBeLeftWithNobodyIsRefusedUnlessTheOldHostTakesIt(t *testing.T) {
	svc, store, _ := teamService(t)
	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "danny"})
	require.NoError(t, err)

	_, stranded := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "gilfoyle", OldHostRole: "qa"})
	same, takes := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "gilfoyle", OldHostRole: "reviewer"})

	var refused *roster.RefusedError
	require.ErrorAs(t, stranded, &refused)
	require.Equal(t, "Gilfoyle is the only reviewer. Pick reviewer for Erlich, or add another reviewer first.", refused.Reason)
	require.NoError(t, takes)
	require.Equal(t, "reviewer", same.OldHost.Role)
	require.Equal(t, []string{"gilfoyle"}, hostsOf(t, store))
}

func TestMakeHost_ARoleWithAnotherHolderIsNotStranded(t *testing.T) {
	store := memory.NewStore()
	svc := newService(store).WithActivity(&fakeActivity{live: map[domain.PersonaID]bool{}, chatting: map[domain.PersonaID]bool{}, engaged: map[domain.PersonaID]domain.Engagement{}})
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "second-reviewer", Name: "Second", Role: "reviewer"})
	require.NoError(t, err)

	_, err = svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "gilfoyle", OldHostRole: "qa"})

	require.NoError(t, err)
	require.Equal(t, []string{"gilfoyle"}, hostsOf(t, store))
}

func TestMakeHost_WaitsWhileTheIncomingPersonaHoldsATaskOrSitsInOrWaitsOnAWarRoom(t *testing.T) {
	for _, engagement := range []domain.Engagement{domain.EngagementAssigned, domain.EngagementBound, domain.EngagementInRoom} {
		t.Run(string(engagement), func(t *testing.T) {
			svc, store, activity := teamService(t)
			activity.engaged["celeste"] = engagement

			change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

			require.NoError(t, err)
			require.Equal(t, []string{"Celeste"}, change.WaitingFor)
			require.Equal(t, []string{"erlich"}, hostsOf(t, store))
			holding := len(activity.holding)
			svc.Settle(t.Context())
			require.Len(t, activity.holding, holding, "a swap that cannot happen holds nobody's run slot")

			delete(activity.engaged, "celeste")
			svc.Settle(t.Context())
			require.Equal(t, []string{"celeste"}, hostsOf(t, store))
		})
	}
}

func TestMakeHost_TheSlotsOfTheIncomingPersonaAndTheSittingHostAreHeldWhileTheSwapIsWritten(t *testing.T) {
	svc, _, activity := teamService(t)

	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.Equal(t, []domain.PersonaID{"celeste", "erlich"}, activity.holding)
}
