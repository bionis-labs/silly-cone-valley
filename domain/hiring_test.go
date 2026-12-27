package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func idsOfTeam(team []domain.Persona) []string {
	out := []string{}
	for _, p := range team {
		out = append(out, p.ID().String())
	}
	return out
}

func TestStartingTeam_IsTheHostAloneAndTheCastIsTheShowsPeople(t *testing.T) {
	require.Equal(t, []string{"erlich"}, idsOfTeam(domain.StartingTeam()))
	require.Equal(t, domain.RoleHost, domain.StartingTeam()[0].Role())
	require.Len(t, domain.Cast(), 17)
	require.True(t, domain.IsPack("monica"))
	require.False(t, domain.IsPack("celeste"))
}

func TestHirable_ListsTheCastNotYetHiredThenTheTombstonesAndNeverWhoIsOnTheFloor(t *testing.T) {
	cast := domain.Cast()
	floor := []domain.Persona{cast[0], cast[8]}
	gone, _ := cast[3].GoHome(teamAt)
	goneCustom, _ := domain.NewPersona("celeste", mustName(t, "Celeste"), domain.RolePM).GoHome(teamAt)
	goneEarlier, _ := cast[1].GoHome(teamAt)

	list := domain.Hirable(floor, []domain.Persona{goneCustom, gone, goneEarlier})

	var ids []string
	for _, c := range list {
		ids = append(ids, c.Persona.ID().String())
		require.Equal(t, c.Persona.Dismissed(), c.Dismissed)
	}
	require.Equal(t, []string{"jared", "bighead", "carla", "gabe", "gwart", "jianyang", "laurie", "russ", "laflamme", "john", "monica", "danny", "becky", "richard", "dinesh", "celeste"}, ids)
}

func TestDismissPersona_RefusesTheHostAnUnknownAndAnAlreadyDismissedPersonaButNotAQueuedMessageTheRosterWaitsFor(t *testing.T) {
	team := domain.Cast()

	_, _, host := domain.DismissPersona(team, nil, "erlich", teamAt)
	_, _, unknown := domain.DismissPersona(team, nil, "nobody", teamAt)
	gone, events, err := domain.DismissPersona(team, nil, "dinesh", teamAt)
	_, _, again := domain.DismissPersona(append(team[:3:3], team[4:]...), []domain.Persona{gone}, "dinesh", teamAt)
	talking, _ := team[3].Enqueue("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01", mustPrompt(t, "hi"), teamAt)
	_, _, queued := domain.DismissPersona([]domain.Persona{talking}, nil, "dinesh", teamAt)

	require.ErrorContains(t, host, "Make another persona host first.")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.NoError(t, err)
	require.True(t, gone.Dismissed())
	require.Equal(t, []domain.Event{domain.PersonaDismissed{PersonaID: "dinesh", At: teamAt}}, events)
	require.ErrorContains(t, again, "Dinesh has already been sent home.")
	require.NoError(t, queued, "a queued message is a wait the roster service keeps, not a refusal")
}

func mustPrompt(t *testing.T, s string) domain.Prompt {
	t.Helper()
	p, err := domain.ParsePrompt(s)
	require.NoError(t, err)
	return p
}

func TestHirePersona_ARehireKeepsTheNameAndRole(t *testing.T) {
	floor := []domain.Persona{domain.Cast()[0]}
	renamed, _ := domain.Cast()[3].Rename(mustName(t, "Dinesh C."), teamAt)
	away, _ := renamed.GoHome(teamAt)

	back, events, err := domain.HirePersona(floor, []domain.Persona{away}, "dinesh", "", teamAt)
	require.NoError(t, err)
	require.False(t, back.Dismissed())
	require.Equal(t, "Dinesh C.", back.Name().String())
	require.Equal(t, []domain.Event{domain.PersonaRehired{PersonaID: "dinesh", Name: mustName(t, "Dinesh C."), Role: domain.RoleBuilder, At: teamAt}}, events)

	fresh, events, err := domain.HirePersona(floor, nil, "gilfoyle", "", teamAt)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{fresh.Created(teamAt)}, events)
}
