package roster_test

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func eventsSince(t *testing.T, store *memory.Store, seq uint64) []domain.Event {
	t.Helper()
	entries, err := store.After(t.Context(), seq, 100)
	require.NoError(t, err)
	out := []domain.Event{}
	for _, e := range entries {
		out = append(out, e.Event)
	}
	return out
}

func lastSeq(t *testing.T, store *memory.Store) uint64 {
	t.Helper()
	snap, err := store.Snapshot(t.Context())
	require.NoError(t, err)
	return snap.AsOf
}

func TestMakeHost_ASecondRequestReplacesTheSwapThatWaits(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"] = true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.Equal(t, []string{"Erlich"}, change.WaitingFor)
	require.Equal(t, []domain.Event{
		domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropReplaced, At: fixedNow},
		domain.PersonaHostSwapPending{PersonaID: "dinesh", OldHostRole: domain.RoleBuilder, At: fixedNow},
	}, eventsSince(t, store, seq))
	activity.live["erlich"] = false
	svc.Settle(t.Context())
	require.Equal(t, []string{"dinesh"}, hostsOf(t, store))
	_, celesteWaits := mustPersona(t, store, "celeste").HostSwap()
	require.False(t, celesteWaits)
}

func TestMakeHost_ASecondRequestThatAppliesAtOnceStillDropsTheSwapThatWaited(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.engaged["celeste"] = domain.EngagementAssigned
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.Empty(t, change.WaitingFor)
	require.Contains(t, eventsSince(t, store, seq), domain.Event(domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropReplaced, At: fixedNow}))
	activity.engaged["celeste"] = domain.EngagementNone
	svc.Settle(t.Context())
	require.Equal(t, []string{"dinesh"}, hostsOf(t, store), "the swap that waited never runs after the one that replaced it")
}

func TestCancelPending_DropsASwapOrASendHomeThatWaitsAndChangesNothingElse(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"] = true
	activity.live["dinesh"] = true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	swap, err := svc.CancelPending(t.Context(), "celeste")
	require.NoError(t, err)
	home, err := svc.CancelPending(t.Context(), "dinesh")
	require.NoError(t, err)
	_, again := svc.CancelPending(t.Context(), "dinesh")
	_, unknown := svc.CancelPending(t.Context(), "nobody")

	require.Empty(t, swap.HostSwapRole)
	require.False(t, home.GoingHome)
	require.ErrorIs(t, again, domain.ErrConflict)
	require.EqualError(t, again, "Nothing is waiting for Dinesh any more.")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.Equal(t, []domain.Event{
		domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropCancelled, At: fixedNow},
		domain.PersonaSendHomeDropped{PersonaID: "dinesh", Reason: domain.DropCancelled, At: fixedNow},
	}, eventsSince(t, store, seq), "a second cancel is refused and writes nothing")
	activity.live["erlich"], activity.live["dinesh"] = false, false
	svc.Settle(t.Context())
	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
	require.False(t, mustPersona(t, store, "dinesh").Dismissed())
}

func TestSendHome_WaitsForTheRunAndSettleSendsThemHomeOnceWithTheirDeskFreed(t *testing.T) {
	svc, store, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh", Desk: new("stealth-garage-1-1")})
	require.NoError(t, err)
	activity.live["dinesh"] = true

	view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	require.True(t, view.GoingHome)
	svc.Settle(t.Context())
	require.False(t, mustPersona(t, store, "dinesh").Dismissed(), "still in a run")
	seq := lastSeq(t, store)

	activity.live["dinesh"] = false
	svc.Settle(t.Context())
	svc.Settle(t.Context())

	gone := mustPersona(t, store, "dinesh")
	require.True(t, gone.Dismissed())
	require.False(t, gone.GoingHome())
	require.Empty(t, gone.Desk())
	require.Equal(t, []domain.Event{domain.PersonaDismissed{PersonaID: "dinesh", At: fixedNow}}, eventsSince(t, store, seq), "applied once")
}

func TestSendHome_AQueuedSendHomeAppliesAfterARestart(t *testing.T) {
	svc, store, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	activity.live["dinesh"] = true
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)

	restarted := newService(store).WithActivity(idle())
	restarted.Settle(t.Context())

	require.True(t, mustPersona(t, store, "dinesh").Dismissed())
}

func TestSendHome_ThePersonWhoWouldBecomeHostIsSentHomeAndTheSwapIsDropped(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"] = true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	activity.live["celeste"] = true

	view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.True(t, view.GoingHome)
	require.Empty(t, view.HostSwapRole, "the swap is dropped as soon as they are going home")
	activity.live["erlich"], activity.live["celeste"] = false, false
	svc.Settle(t.Context())
	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
	require.True(t, mustPersona(t, store, "celeste").Dismissed())
}

func TestSendHome_AnIdleIncomingHostIsSentHomeAtOnceAndTheSwapIsDroppedWithTheReason(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"] = true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})

	require.NoError(t, err)
	events := eventsSince(t, store, seq)
	require.Contains(t, events, domain.Event(domain.PersonaHostSwapDropped{PersonaID: "celeste", Reason: domain.DropSentHome, At: fixedNow}))
	require.Contains(t, events, domain.Event(domain.PersonaDismissed{PersonaID: "celeste", At: fixedNow}))
	activity.live["erlich"] = false
	svc.Settle(t.Context())
	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
}

func TestSettle_DropsASwapWhoseRoleRuleNoLongerHoldsAndSaysWhy(t *testing.T) {
	store := memory.NewStore()
	activity := idle()
	svc := newService(store).WithActivity(activity)
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	_, err := svc.Add(t.Context(), roster.AddInput{ID: "second-reviewer", Name: "Second", Role: "reviewer"})
	require.NoError(t, err)
	activity.live["erlich"] = true
	_, err = svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "gilfoyle", OldHostRole: "qa"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "second-reviewer"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	activity.live["erlich"] = false
	svc.Settle(t.Context())

	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
	require.Equal(t, []domain.Event{domain.PersonaHostSwapDropped{PersonaID: "gilfoyle", Reason: domain.DropRefused, Note: "Gilfoyle is the only reviewer. Pick reviewer for Erlich, or add another reviewer first.", At: fixedNow}}, eventsSince(t, store, seq))
}

func TestHire_SomeoneGoingHomeStaysOnTheFloorAndNothingElseChanges(t *testing.T) {
	svc, store, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	activity.live["dinesh"] = true
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	view, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.False(t, view.GoingHome)
	require.Equal(t, []domain.Event{domain.PersonaSendHomeDropped{PersonaID: "dinesh", Reason: domain.DropHired, At: fixedNow}}, eventsSince(t, store, seq))
	activity.live["dinesh"] = false
	svc.Settle(t.Context())
	require.False(t, mustPersona(t, store, "dinesh").Dismissed())
}

func TestMakeHost_SomeoneGoingHomeIsKeptOnTheFloorForTheSwap(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["celeste"] = true
	_, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "celeste"})
	require.NoError(t, err)
	activity.live["erlich"] = true

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.False(t, change.NewHost.GoingHome)
	require.Equal(t, "pm", change.NewHost.HostSwapRole)
	activity.live["erlich"], activity.live["celeste"] = false, false
	svc.Settle(t.Context())
	require.Equal(t, []string{"celeste"}, hostsOf(t, store))
	require.False(t, mustPersona(t, store, "celeste").Dismissed())
}

func TestSettle_WithNothingWaitingWritesNothing(t *testing.T) {
	svc, store, _ := teamService(t)
	seq := lastSeq(t, store)

	svc.Settle(t.Context())

	require.Empty(t, eventsSince(t, store, seq))
}

func TestPendingChanges_PropertyAnyInterleavingKeepsOneHostAndAtMostOneSwapWaiting(t *testing.T) {
	ids := []string{"erlich", "richard", "jared", "dinesh", "bighead", "gilfoyle", "celeste"}
	for seed := range uint64(40) {
		svc, store, activity := teamService(t)
		r := rand.New(rand.NewPCG(seed, 7))
		for step := range 60 {
			id := ids[r.IntN(len(ids))]
			appliedAtOnce := false
			switch r.IntN(8) {
			case 0:
				change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: id})
				appliedAtOnce = err == nil && len(change.WaitingFor) == 0
			case 1:
				_, _ = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: id})
			case 2:
				_, _ = svc.CancelPending(t.Context(), id)
			case 3:
				_, _ = svc.Hire(t.Context(), roster.HireInput{PersonaID: id})
			case 4:
				activity.live[domain.PersonaID(id)] = !activity.live[domain.PersonaID(id)]
				activity.planning = r.IntN(4) == 0
			case 5:
				svc.Settle(t.Context())
			case 6:
				kinds := []domain.Engagement{domain.EngagementNone, domain.EngagementInRoom, domain.EngagementModerating, domain.EngagementResumable, domain.EngagementAssigned, domain.EngagementBound}
				activity.engaged[domain.PersonaID(id)] = kinds[r.IntN(len(kinds))]
				activity.chatting[domain.PersonaID(id)] = r.IntN(2) == 0
			case 7:
				roles := []string{"builder", "qa", "pm", "architect"}
				_, _ = svc.SetRole(t.Context(), id, roles[r.IntN(len(roles))])
			}
			snap, err := store.Snapshot(t.Context())
			require.NoError(t, err)
			requireOneHost(t, snap.Personas)
			waiting := 0
			for _, p := range snap.Personas {
				if _, pending := p.HostSwap(); pending {
					waiting++
					require.NotEqual(t, domain.RoleHost, p.Role(), "seed %d step %d", seed, step)
				}
				if _, changes := p.RoleChange(); changes {
					_, hosts := p.HostSwap()
					require.False(t, hosts || p.GoingHome() || p.Role() == domain.RoleHost, "seed %d step %d: a role change waits alone", seed, step)
				}
			}
			require.LessOrEqual(t, waiting, 1, "seed %d step %d", seed, step)
			if appliedAtOnce {
				require.Zero(t, waiting, "seed %d step %d: a swap that happened at once replaces the one that waited", seed, step)
			}
			for _, p := range snap.Dismissed {
				require.False(t, p.ChangeWaits(), "seed %d step %d: %s is home and still waits", seed, step, p.ID())
			}
		}
		clear(activity.live)
		clear(activity.engaged)
		clear(activity.chatting)
		activity.planning = false
		svc.Settle(t.Context())
		snap, err := store.Snapshot(t.Context())
		require.NoError(t, err)
		for _, p := range snap.Personas {
			require.False(t, p.ChangeWaits(), "seed %d: once everyone is free nothing waits, %s does", seed, p.ID())
		}
	}
}

func TestMakeHost_StopsTheIdleChatsOfTheHostAndTheIncomingPersonaAndSwapsAtOnce(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.chatting["erlich"], activity.chatting["celeste"] = true, true

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.Empty(t, change.WaitingFor)
	require.Equal(t, []string{"celeste"}, hostsOf(t, store))
	require.ElementsMatch(t, []domain.PersonaID{"celeste", "erlich"}, activity.stopped)
}

func TestSendHome_StopsAnIdleChatAndSendsThemHomeAtOnce(t *testing.T) {
	svc, _, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	activity.chatting["dinesh"] = true

	view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})

	require.NoError(t, err)
	require.True(t, view.Dismissed)
	require.Equal(t, []domain.PersonaID{"dinesh"}, activity.stopped)
}

func TestMakeHost_WaitsForTheIncomingPersonasOwnLiveRunAndTakesNobodysSlotMeanwhile(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["celeste"] = true

	change, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})

	require.NoError(t, err)
	require.Equal(t, []string{"Celeste"}, change.WaitingFor)
	require.Empty(t, activity.holding)
	activity.live["celeste"] = false
	svc.Settle(t.Context())
	require.Equal(t, []string{"celeste"}, hostsOf(t, store))
}

func TestSettle_ASuggestionThatArrivesWhileTheSwapWaitsHoldsItUntilTheOwnerClearsIt(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"] = true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a changelog")
	require.NoError(t, err)
	const suggestion = domain.SuggestionID("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	_, err = store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.SuggestGoal(suggestion, brief, "", fixedNow)
	})
	require.NoError(t, err)
	activity.live["erlich"] = false
	seq := lastSeq(t, store)

	svc.Settle(t.Context())

	require.Equal(t, []string{"erlich"}, hostsOf(t, store))
	require.Empty(t, eventsSince(t, store, seq), "the swap still waits and is not dropped")
	_, err = store.UpdatePersona(t.Context(), "erlich", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		return p.DismissSuggestion(suggestion, fixedNow)
	})
	require.NoError(t, err)
	svc.Settle(t.Context())
	require.Equal(t, []string{"celeste"}, hostsOf(t, store))
}

func TestSendHome_WaitsWhileTheyAreInARoomModerateOneOrHaveATaskRunToResumeAndNotForAPlainAssignment(t *testing.T) {
	for _, held := range []domain.Engagement{domain.EngagementInRoom, domain.EngagementModerating, domain.EngagementResumable} {
		t.Run(string(held), func(t *testing.T) {
			svc, store, activity := teamService(t)
			activity.engaged["dinesh"] = held

			view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})

			require.NoError(t, err)
			require.True(t, view.GoingHome)
			require.Empty(t, activity.holding)
			svc.Settle(t.Context())
			require.False(t, mustPersona(t, store, "dinesh").Dismissed())
			delete(activity.engaged, "dinesh")
			svc.Settle(t.Context())
			require.True(t, mustPersona(t, store, "dinesh").Dismissed())
		})
	}
	for _, free := range []domain.Engagement{domain.EngagementAssigned, domain.EngagementBound} {
		t.Run(string(free), func(t *testing.T) {
			svc, _, activity := teamService(t)
			activity.engaged["dinesh"] = free

			view, err := svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})

			require.NoError(t, err)
			require.True(t, view.Dismissed, "their task waits for them")
		})
	}
}

func TestHire_SomeoneGoingHomeWithADeskIsRefusedAndStillGoesHome(t *testing.T) {
	svc, store, activity := hostTeam(t)
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	activity.live["dinesh"] = true
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	desk := "stealth-garage-1-2"
	seq := lastSeq(t, store)

	_, err = svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh", Desk: &desk})

	require.ErrorIs(t, err, domain.ErrConflict)
	require.EqualError(t, err, "Dinesh is still on the floor. Hire them without a desk to keep them, then move them to a desk.")
	require.Empty(t, eventsSince(t, store, seq))
	require.True(t, mustPersona(t, store, "dinesh").GoingHome())
}

func TestHireAndCancelPending_KeepingSomeoneGoingHomeTellsTheArrivalHooks(t *testing.T) {
	store := memory.NewStore()
	arrivals := 0
	activity := idle()
	svc := newService(store).WithActivity(activity).OnArrival(func() { arrivals++ })
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamHost))
	_, err := svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	activity.live["dinesh"] = true

	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.Hire(t.Context(), roster.HireInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	_, err = svc.CancelPending(t.Context(), "dinesh")
	require.NoError(t, err)

	require.Equal(t, 3, arrivals, "the hire, the hire that kept them and the cancel")
}
