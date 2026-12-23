package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestRoleChange_WaitsOnceIsReplacedByAnotherAndIsDroppedOnceWithItsReason(t *testing.T) {
	dinesh := domain.Cast()[3]

	waiting, events := dinesh.WaitForRole(domain.RoleQA, teamAt)
	again, more := waiting.WaitForRole(domain.RoleQA, teamAt)
	other, replaced := again.WaitForRole(domain.RoleUX, teamAt)
	kept, dropped := other.DropRoleChange(domain.DropCancelled, teamAt)
	_, none := kept.DropRoleChange(domain.DropCancelled, teamAt)

	require.Equal(t, []domain.Event{domain.PersonaRolePending{PersonaID: "dinesh", Role: domain.RoleQA, At: teamAt}}, events)
	require.Empty(t, more, "asking twice changes nothing")
	require.Equal(t, []domain.Event{domain.PersonaRolePending{PersonaID: "dinesh", Role: domain.RoleUX, At: teamAt}}, replaced)
	require.Equal(t, domain.RoleBuilder, other.Role(), "they keep their role while they wait")
	require.True(t, other.ChangeWaits())
	require.Equal(t, []domain.Event{domain.PersonaRoleDropped{PersonaID: "dinesh", Reason: domain.DropCancelled, At: teamAt}}, dropped)
	require.False(t, kept.ChangeWaits())
	require.Empty(t, none)
}

func TestCheckRoleChange_RefusesTheHostARoleOfHostAndSomeoneWithAnotherChangeWaiting(t *testing.T) {
	cast := domain.Cast()
	host, dinesh := cast[0], cast[3]
	leaving, _ := dinesh.WaitToGoHome(teamAt)
	gone, _ := dinesh.GoHome(teamAt)
	hosting, _ := dinesh.WaitToHost(domain.RoleBuilder, teamAt)

	require.NoError(t, dinesh.CheckRoleChange(domain.RoleQA))
	require.ErrorIs(t, dinesh.CheckRoleChange(domain.RoleHost), domain.ErrInvalid)
	for says, p := range map[string]domain.Persona{
		"Erlich is the host. Make another persona host first.":        host,
		"Dinesh is waiting to go home. Cancel that first.":            leaving,
		"Dinesh was already sent home. Hire them to bring them back.": gone,
		"Dinesh is waiting to become the host. Cancel that first.":    hosting,
	} {
		err := p.CheckRoleChange(domain.RoleQA)
		require.ErrorIs(t, err, domain.ErrConflict)
		require.ErrorContains(t, err, says)
	}
}

func TestRoleChange_AnotherChangeOfTheSamePersonDropsTheOneThatWaits(t *testing.T) {
	waiting, _ := domain.Cast()[3].WaitForRole(domain.RoleQA, teamAt)
	for name, c := range map[string]struct {
		change func(domain.Persona, time.Time) (domain.Persona, []domain.Event)
		reason domain.DropReason
	}{
		"waits to go home": {domain.Persona.WaitToGoHome, domain.DropSentHome},
		"goes home":        {domain.Persona.GoHome, domain.DropSentHome},
		"waits to host": {func(p domain.Persona, at time.Time) (domain.Persona, []domain.Event) {
			return p.WaitToHost(domain.RoleBuilder, at)
		}, domain.DropMadeHost},
	} {
		t.Run(name, func(t *testing.T) {
			next, events := c.change(waiting, teamAt)

			_, still := next.RoleChange()
			require.False(t, still)
			require.Equal(t, domain.Event(domain.PersonaRoleDropped{PersonaID: "dinesh", Reason: c.reason, At: teamAt}), events[0])
		})
	}

	changed, events := waiting.ChangeRole(domain.RoleQA, teamAt)
	_, still := changed.RoleChange()
	require.False(t, still, "the change that waited has happened")
	require.Equal(t, []domain.Event{domain.PersonaRoleChanged{PersonaID: "dinesh", From: domain.RoleBuilder, To: domain.RoleQA, At: teamAt}}, events)

	cancelled, _, err := waiting.CancelPending(teamAt)
	require.NoError(t, err)
	require.False(t, cancelled.ChangeWaits())
}

func TestRestorePersona_KeepsARoleChangeThatWaitsAndDropsOneThatCannotHold(t *testing.T) {
	waiting, _ := domain.Cast()[3].WaitForRole(domain.RoleQA, teamAt)
	kept, err := domain.RestorePersona(waiting.Snapshot())
	require.NoError(t, err)
	require.Equal(t, waiting, kept)

	host := domain.Cast()[0].Snapshot()
	host.RoleChange = domain.RoleQA
	gone := waiting.Snapshot()
	gone.DismissedAt = teamAt
	toHost, unknown := waiting.Snapshot(), waiting.Snapshot()
	toHost.RoleChange, unknown.RoleChange = domain.RoleHost, "astronaut"
	for _, snap := range []domain.PersonaSnapshot{host, gone, toHost, unknown} {
		p, err := domain.RestorePersona(snap)
		require.NoError(t, err)
		_, waits := p.RoleChange()
		require.False(t, waits)
	}
}
