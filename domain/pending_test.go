package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestSendHomePending_WaitsOnceAndIsDroppedOnceWithItsReason(t *testing.T) {
	dinesh := domain.Cast()[3]

	going, events := dinesh.WaitToGoHome(teamAt)
	again, more := going.WaitToGoHome(teamAt)
	kept, dropped := again.StayOnFloor(domain.DropHired, teamAt)
	_, none := kept.StayOnFloor(domain.DropCancelled, teamAt)

	require.True(t, going.GoingHome())
	require.Equal(t, []domain.Event{domain.PersonaSendHomePending{PersonaID: "dinesh", At: teamAt}}, events)
	require.Empty(t, more, "asking twice changes nothing")
	require.False(t, kept.GoingHome())
	require.Equal(t, []domain.Event{domain.PersonaSendHomeDropped{PersonaID: "dinesh", Reason: domain.DropHired, At: teamAt}}, dropped)
	require.Empty(t, none)
}

func TestGoHome_AppliesAPendingSendHomeAndDropsAPendingHostSwapOfTheSamePerson(t *testing.T) {
	waiting, _ := domain.Cast()[3].WaitToHost(domain.RoleBuilder, teamAt)
	waiting, _ = waiting.WaitToGoHome(teamAt)

	gone, events := waiting.GoHome(teamAt)

	require.True(t, gone.Dismissed())
	require.False(t, gone.GoingHome())
	_, pending := gone.HostSwap()
	require.False(t, pending)
	require.Equal(t, []domain.Event{
		domain.PersonaHostSwapDropped{PersonaID: "dinesh", Reason: domain.DropSentHome, At: teamAt},
		domain.PersonaDismissed{PersonaID: "dinesh", At: teamAt},
	}, events)
}

func TestSwapHost_ClearsThePendingSwapItAppliesAndKeepsAPersonGoingHomeOnTheFloor(t *testing.T) {
	team := domain.Cast()
	team[3], _ = team[3].WaitToHost(domain.RoleBuilder, teamAt)
	team[3], _ = team[3].WaitToGoHome(teamAt)

	swap, err := domain.SwapHost(team, "dinesh", domain.RoleBuilder, teamAt)

	require.NoError(t, err)
	_, pending := swap.NewHost.HostSwap()
	require.False(t, pending, "the swap that waited has happened")
	require.False(t, swap.NewHost.GoingHome(), "the new host stays")
	require.Contains(t, swap.Events, domain.Event(domain.PersonaSendHomeDropped{PersonaID: "dinesh", Reason: domain.DropMadeHost, At: teamAt}))
}

func TestPendingHostSwap_IsTheOnePersonWaitingToHostAndCancelPendingDropsEither(t *testing.T) {
	team := domain.Cast()
	_, none := domain.PendingHostSwap(team)
	team[3], _ = team[3].WaitToHost(domain.RoleBuilder, teamAt)

	found, pending := domain.PendingHostSwap(team)
	cancelled, events, err := found.CancelPending(teamAt)

	require.NoError(t, err)
	require.False(t, none)
	require.True(t, pending)
	require.Equal(t, domain.PersonaID("dinesh"), found.ID())
	_, still := cancelled.HostSwap()
	require.False(t, still)
	require.Equal(t, []domain.Event{domain.PersonaHostSwapDropped{PersonaID: "dinesh", Reason: domain.DropCancelled, At: teamAt}}, events)
}

func TestCheckHostSwap_KeepsTheRoleRuleAndTheRefusalsOfSwapHost(t *testing.T) {
	team := domain.Cast()

	current, incoming, err := domain.CheckHostSwap(team, "richard", domain.RolePM)
	_, _, already := domain.CheckHostSwap(team, "erlich", domain.RolePM)

	require.ErrorContains(t, err, "Richard is the only architect. Pick architect for Erlich, or add another architect first.")
	require.Equal(t, domain.Persona{}, current)
	require.Equal(t, domain.Persona{}, incoming)
	require.ErrorIs(t, already, domain.ErrConflict)

	current, incoming, err = domain.CheckHostSwap(team, "dinesh", domain.RoleBuilder)
	require.NoError(t, err)
	require.Equal(t, domain.PersonaID("erlich"), current.ID())
	require.Equal(t, domain.PersonaID("dinesh"), incoming.ID())
}

func TestSwapHost_GivesTheNewHostTheGoalSuggestionsThatWait(t *testing.T) {
	team := domain.Cast()
	brief, err := domain.ParseBrief("Add a changelog")
	require.NoError(t, err)
	const id = domain.SuggestionID("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	suggested, _, err := team[0].RequestGoal(id, "jared", "proj-1", brief, teamAt)
	require.NoError(t, err)
	team[0] = suggested
	later := teamAt.Add(time.Hour)

	swap, err := domain.SwapHost(team, "dinesh", domain.RoleBuilder, later)

	require.NoError(t, err)
	require.Empty(t, swap.OldHost.Suggestions())
	require.Equal(t, suggested.Suggestions(), swap.NewHost.Suggestions())
	require.Equal(t, domain.SuggestionResolved{PersonaID: "erlich", SuggestionID: id, Outcome: domain.SuggestionMoved, At: later}, swap.Events[0])
	require.Equal(t, domain.GoalSuggested{PersonaID: "dinesh", SuggestionID: id, Brief: "Add a changelog", From: "jared", ProjectID: "proj-1", At: later}, swap.Events[len(swap.Events)-1])
}

func TestChangeWaits_IsTrueWhileASendHomeOrASwapWaitsForThePerson(t *testing.T) {
	dinesh := domain.Cast()[3]
	going, _ := dinesh.WaitToGoHome(teamAt)
	hosting, _ := dinesh.WaitToHost(domain.RoleBuilder, teamAt)
	cancelled, _, err := hosting.CancelPending(teamAt)
	require.NoError(t, err)

	require.False(t, dinesh.ChangeWaits())
	require.True(t, going.ChangeWaits())
	require.True(t, hosting.ChangeWaits())
	require.False(t, cancelled.ChangeWaits())
}

func TestCancelPending_RefusesSomeoneAlreadySentHomeOrWithNothingWaitingAndWritesNothing(t *testing.T) {
	dinesh := domain.Cast()[3]
	going, _ := dinesh.WaitToGoHome(teamAt)
	gone, _, err := domain.DismissPersona([]domain.Persona{going}, nil, "dinesh", teamAt)
	require.NoError(t, err)

	_, home, homeErr := gone.CancelPending(teamAt)
	_, idle, idleErr := dinesh.CancelPending(teamAt)

	require.ErrorContains(t, homeErr, "Dinesh was already sent home. Hire them to bring them back.")
	require.ErrorIs(t, homeErr, domain.ErrConflict)
	require.Empty(t, home)
	require.ErrorContains(t, idleErr, "Nothing is waiting for Dinesh any more.")
	require.Empty(t, idle)
}

func TestRestorePersona_DropsPendingChangesThatCannotHold(t *testing.T) {
	snap := domain.Cast()[0].Snapshot()
	snap.GoingHome, snap.HostSwap = true, domain.RoleBuilder
	host, err := domain.RestorePersona(snap)
	require.NoError(t, err)
	_, pending := host.HostSwap()
	require.False(t, pending, "the host never waits to become host")

	gone := domain.Cast()[3].Snapshot()
	gone.DismissedAt, gone.GoingHome, gone.HostSwap = teamAt, true, domain.RolePM
	away, err := domain.RestorePersona(gone)
	require.NoError(t, err)
	_, pending = away.HostSwap()
	require.False(t, away.GoingHome())
	require.False(t, pending)

	odd := domain.Cast()[3].Snapshot()
	odd.HostSwap = "astronaut"
	strange, err := domain.RestorePersona(odd)
	require.NoError(t, err)
	_, pending = strange.HostSwap()
	require.False(t, pending)
}

func TestParseDropReason_TakesOnlyTheReasonsTheEngineWrites(t *testing.T) {
	for _, r := range []string{"cancelled", "replaced", "sent_home", "hired", "made_host", "refused"} {
		got, err := domain.ParseDropReason(r)
		require.NoError(t, err)
		require.Equal(t, r, got.String())
	}
	_, err := domain.ParseDropReason("bored")
	require.ErrorIs(t, err, domain.ErrInvalid)
}
