package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParseWorkRequest_BuildsABriefFromWhatWhyAndRole(t *testing.T) {
	request, err := domain.ParseWorkRequest("  Redo the header  ", "The builder cannot judge spacing", "ux")
	require.NoError(t, err)
	brief, err := request.Brief()
	require.NoError(t, err)
	require.Equal(t, "Redo the header\n\nWanted: ux.\n\nWhy: The builder cannot judge spacing", brief.String())
	require.Equal(t, domain.RoleUX, request.Role())

	plain, err := domain.ParseWorkRequest("Redo the header", "", "")
	require.NoError(t, err)
	plainBrief, err := plain.Brief()
	require.NoError(t, err)
	require.Equal(t, "Redo the header", plainBrief.String())
}

func TestParseWorkRequest_RefusesWhatItCannotUse(t *testing.T) {
	for name, args := range map[string][3]string{
		"nothing wanted":       {"  ", "", ""},
		"a NUL":                {"a\x00b", "", ""},
		"too much wanted":      {strings.Repeat("x", 1001), "", ""},
		"too much explanation": {"x", strings.Repeat("y", 501), ""},
		"a role that is not":   {"x", "", "wizard"},
		"the host":             {"x", "", "host"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := domain.ParseWorkRequest(args[0], args[1], args[2])
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestRequestGoal_OnlyTheHostTakesRequestsAndEachAskerHasThree(t *testing.T) {
	at := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	team := domain.Cast()
	var host, builder domain.Persona
	for _, p := range team {
		switch p.ID() {
		case "erlich":
			host = p
		case "dinesh":
			builder = p
		}
	}
	brief, err := domain.ParseBrief("Redo the header")
	require.NoError(t, err)

	_, _, err = builder.RequestGoal("00000000-0000-4000-8000-000000000001", "jared", "", brief, at)
	require.ErrorIs(t, err, domain.ErrConflict)

	for i := range 3 {
		var events []domain.Event
		host, events, err = host.RequestGoal(domain.SuggestionID("00000000-0000-4000-8000-00000000000"+string(rune('1'+i))), "dinesh", "proj-1", brief, at)
		require.NoError(t, err)
		require.Equal(t, domain.GoalSuggested{PersonaID: "erlich", SuggestionID: domain.SuggestionID("00000000-0000-4000-8000-00000000000" + string(rune('1'+i))), Brief: "Redo the header", From: "dinesh", ProjectID: "proj-1", At: at}, events[0])
	}
	_, _, err = host.RequestGoal("00000000-0000-4000-8000-000000000009", "dinesh", "", brief, at)
	require.ErrorIs(t, err, domain.ErrConflict)
	require.ErrorContains(t, err, "3 requests waiting")

	host, _, err = host.RequestGoal("00000000-0000-4000-8000-000000000008", "jared", "", brief, at)
	require.NoError(t, err)
	require.Len(t, host.Suggestions(), 4)
	full, _, err := host.RequestGoal("00000000-0000-4000-8000-000000000007", "jared", "", brief, at)
	require.NoError(t, err)
	_, _, err = full.RequestGoal("00000000-0000-4000-8000-000000000006", "jared", "", brief, at)
	require.ErrorContains(t, err, "5 goal suggestions waiting")
}
