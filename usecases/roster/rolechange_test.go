package roster_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/memory"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

func TestSetRole_AFreePersonaChangesAtOnceTheirIdleChatEndsAndTheTeamHears(t *testing.T) {
	store := memory.NewStore()
	arrivals := 0
	activity := idle()
	svc := newService(store).WithActivity(activity).OnArrival(func() { arrivals++ })
	require.NoError(t, svc.Bootstrap(t.Context(), roster.TeamFull))
	before := mustPersona(t, store, "richard")
	activity.chatting["richard"] = true
	seq, heard := lastSeq(t, store), arrivals

	view, err := svc.SetRole(t.Context(), "richard", "builder")

	require.NoError(t, err)
	require.Equal(t, "builder", view.Role)
	require.Empty(t, view.NextRole)
	require.Equal(t, []domain.PersonaID{"richard"}, activity.stopped)
	require.Equal(t, []domain.Event{domain.PersonaRoleChanged{PersonaID: "richard", From: domain.RoleArchitect, To: domain.RoleBuilder, At: fixedNow}}, eventsSince(t, store, seq))
	require.Equal(t, 1, arrivals-heard)
	after := mustPersona(t, store, "richard")
	require.Equal(t, before.Brief(), after.Brief())
	require.Equal(t, before.Look(), after.Look())
	require.Equal(t, before.Desk(), after.Desk())
}

func TestSetRole_ABusyPersonaChangesOnceWhenTheyAreFreeEvenAfterARestart(t *testing.T) {
	for name, busy := range map[string]func(*fakeActivity){
		"in a run":             func(a *fakeActivity) { a.live["dinesh"] = true },
		"with a task assigned": func(a *fakeActivity) { a.engaged["dinesh"] = domain.EngagementAssigned },
		"with a run to resume": func(a *fakeActivity) { a.engaged["dinesh"] = domain.EngagementResumable },
		"in a discussion room": func(a *fakeActivity) { a.engaged["dinesh"] = domain.EngagementInRoom },
	} {
		t.Run(name, func(t *testing.T) {
			svc, store, activity := teamService(t)
			busy(activity)

			view, err := svc.SetRole(t.Context(), "dinesh", "qa")
			require.NoError(t, err)
			require.Equal(t, "builder", view.Role)
			require.Equal(t, "qa", view.NextRole)
			svc.Settle(t.Context())
			require.Equal(t, domain.RoleBuilder, mustPersona(t, store, "dinesh").Role(), "still busy")
			seq := lastSeq(t, store)

			arrivals := 0
			restarted := newService(store).WithActivity(idle()).OnArrival(func() { arrivals++ })
			restarted.Settle(t.Context())
			restarted.Settle(t.Context())

			require.Equal(t, []domain.Event{domain.PersonaRoleChanged{PersonaID: "dinesh", From: domain.RoleBuilder, To: domain.RoleQA, At: fixedNow}}, eventsSince(t, store, seq), "applied once")
			require.False(t, mustPersona(t, store, "dinesh").ChangeWaits())
			require.Equal(t, 1, arrivals)
		})
	}
}

func TestSetRole_AMessageInTheirQueueIsAnsweredInTheOldRoleFirst(t *testing.T) {
	svc, store, _ := teamService(t)
	_, err := store.UpdatePersona(t.Context(), "dinesh", func(p domain.Persona) (domain.Persona, []domain.Event, error) {
		queued, events := p.Enqueue("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", mustPrompt(t, "are you there?"), fixedNow)
		return queued, events, nil
	})
	require.NoError(t, err)

	view, err := svc.SetRole(t.Context(), "dinesh", "qa")

	require.NoError(t, err)
	require.Equal(t, "builder", view.Role)
	require.Equal(t, "qa", view.NextRole)
}

func TestSetRole_PickingTheRoleTheyHaveOrCancellingDropsTheChangeThatWaits(t *testing.T) {
	for name, drop := range map[string]func(*testing.T, *roster.Service) (roster.PersonaView, error){
		"the role they have": func(t *testing.T, svc *roster.Service) (roster.PersonaView, error) {
			return svc.SetRole(t.Context(), "dinesh", "builder")
		},
		"cancel": func(t *testing.T, svc *roster.Service) (roster.PersonaView, error) {
			return svc.CancelPending(t.Context(), "dinesh")
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, store, activity := teamService(t)
			activity.live["dinesh"] = true
			_, err := svc.SetRole(t.Context(), "dinesh", "qa")
			require.NoError(t, err)
			seq := lastSeq(t, store)

			view, err := drop(t, svc)

			require.NoError(t, err)
			require.Empty(t, view.NextRole)
			require.Equal(t, []domain.Event{domain.PersonaRoleDropped{PersonaID: "dinesh", Reason: domain.DropCancelled, At: fixedNow}}, eventsSince(t, store, seq))
			activity.live["dinesh"] = false
			svc.Settle(t.Context())
			require.Equal(t, domain.RoleBuilder, mustPersona(t, store, "dinesh").Role())
		})
	}
}

func TestSetRole_PickingTheRoleTheyHaveWithNothingWaitingWritesNothing(t *testing.T) {
	svc, store, _ := teamService(t)
	seq := lastSeq(t, store)

	view, err := svc.SetRole(t.Context(), "dinesh", "builder")

	require.NoError(t, err)
	require.Equal(t, "builder", view.Role)
	require.Empty(t, eventsSince(t, store, seq))
}

func TestSetRole_RefusesWhatCannotBeAndWritesNothing(t *testing.T) {
	svc, store, activity := teamService(t)
	activity.live["erlich"], activity.live["dinesh"] = true, true
	_, err := svc.MakeHost(t.Context(), roster.MakeHostInput{PersonaID: "celeste"})
	require.NoError(t, err)
	_, err = svc.SendHome(t.Context(), roster.SendHomeInput{PersonaID: "dinesh"})
	require.NoError(t, err)
	seq := lastSeq(t, store)

	for _, c := range []struct {
		persona, role string
		kind          error
		says          string
	}{
		{"erlich", "builder", domain.ErrConflict, "Erlich is the host. Make another persona host first."},
		{"celeste", "builder", domain.ErrConflict, "Celeste is waiting to become the host. Cancel that first."},
		{"dinesh", "qa", domain.ErrConflict, "Dinesh is waiting to go home. Cancel that first."},
		{"richard", "host", domain.ErrInvalid, "Use Make host"},
		{"richard", "astronaut", domain.ErrInvalid, ""},
		{"nobody", "builder", domain.ErrNotFound, ""},
	} {
		_, err := svc.SetRole(t.Context(), c.persona, c.role)
		require.ErrorIs(t, err, c.kind, c.persona)
		require.ErrorContains(t, err, c.says)
	}
	require.Empty(t, eventsSince(t, store, seq))
}
