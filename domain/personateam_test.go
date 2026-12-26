package domain_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var teamAt = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func mustName(t *testing.T, s string) domain.Name {
	t.Helper()
	n, err := domain.ParseName(s)
	require.NoError(t, err)
	return n
}

func mustBrief(t *testing.T, s string) domain.PersonaBrief {
	t.Helper()
	b, err := domain.ParsePersonaBrief(s)
	require.NoError(t, err)
	return b
}

func requireOneHost(t *testing.T, team []domain.Persona) {
	t.Helper()
	hosts := 0
	for _, p := range team {
		if p.Role() == domain.RoleHost {
			hosts++
		}
	}
	require.Equal(t, 1, hosts, "exactly one persona holds the host role")
}

func withCeleste(t *testing.T) ([]domain.Persona, domain.Persona) {
	t.Helper()
	team := domain.Cast()
	celeste, events, err := domain.AddPersona(team, nil, "celeste", mustName(t, "Celeste"), domain.RolePM, mustBrief(t, "Plain words."), teamAt)
	require.NoError(t, err)
	require.Len(t, events, 1)
	return append(team, celeste), celeste
}

func TestMaxPersonas_IsTheNumberOfDesksInTheGoldenFile(t *testing.T) {
	raw, err := os.ReadFile("testdata/desks.txt")
	require.NoError(t, err)
	want := len(strings.Split(strings.TrimSpace(string(raw)), "\n"))

	require.Equal(t, want, domain.MaxPersonas)
	require.Equal(t, len(domain.Cast())+1, domain.MaxPersonas, "every pack desk and the one spare desk")
}

func TestIsPack_IsTrueForTheFifteenPackPersonasOnly(t *testing.T) {
	for _, p := range domain.Cast() {
		require.True(t, domain.IsPack(p.ID()), p.ID())
		require.False(t, p.Custom())
	}
	require.False(t, domain.IsPack("celeste"))
}

func TestParsePersonaBrief(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		valid bool
	}{
		{"plain", "Be brief.", "Be brief.", true},
		{"empty clears it", "", "", true},
		{"trimmed", "  hi \n", "hi", true},
		{"newline and tab", "a\n\tb", "a\n\tb", true},
		{"exactly the limit", strings.Repeat("é", 20000), strings.Repeat("é", 20000), true},
		{"over the limit", strings.Repeat("é", 20001), "", false},
		{"nul", "a\x00b", "", false},
		{"escape", "a\x1bb", "", false},
		{"carriage return", "a\rb", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := domain.ParsePersonaBrief(tt.input)
			if !tt.valid {
				require.ErrorIs(t, err, domain.ErrInvalid)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got.String())
		})
	}
}

func TestAddPersona(t *testing.T) {
	t.Run("a new persona has the brief it was given", func(t *testing.T) {
		_, celeste := withCeleste(t)

		require.True(t, celeste.Custom())
		require.Equal(t, "Plain words.", celeste.Brief().String())
		require.Equal(t, domain.RolePM, celeste.Role())
	})

	t.Run("the host role is refused with a pointer to Make host", func(t *testing.T) {
		_, _, err := domain.AddPersona(domain.Cast(), nil, "celeste", mustName(t, "Celeste"), domain.RoleHost, domain.PersonaBrief{}, teamAt)

		require.ErrorIs(t, err, domain.ErrInvalid)
		require.Contains(t, err.Error(), "Make host")
	})

	t.Run("an id already in the team is refused, a pack id too", func(t *testing.T) {
		team, _ := withCeleste(t)

		_, _, again := domain.AddPersona(team, nil, "celeste", mustName(t, "Celeste Two"), domain.RolePM, domain.PersonaBrief{}, teamAt)
		_, _, pack := domain.AddPersona(nil, nil, "erlich", mustName(t, "Erlich"), domain.RolePM, domain.PersonaBrief{}, teamAt)

		require.ErrorIs(t, again, domain.ErrConflict)
		require.ErrorIs(t, pack, domain.ErrConflict)
	})

	t.Run("ids that name the owner, the engine or no one are reserved", func(t *testing.T) {
		for _, id := range []domain.PersonaID{"owner", "engine", "none"} {
			_, _, err := domain.AddPersona(domain.Cast(), nil, id, mustName(t, "Someone"), domain.RoleBuilder, domain.PersonaBrief{}, teamAt)

			var conflict *domain.ConflictError
			require.ErrorAs(t, err, &conflict, id)
			require.Equal(t, "That id is reserved.", conflict.Reason, id)
		}
		_, _, near := domain.AddPersona(domain.Cast(), nil, "owner-2", mustName(t, "Someone"), domain.RoleBuilder, domain.PersonaBrief{}, teamAt)
		require.NoError(t, near)
	})

	t.Run("the sixteenth persona fits and the seventeenth has no desk", func(t *testing.T) {
		team, _ := withCeleste(t)
		require.Len(t, team, domain.MaxPersonas)

		_, _, err := domain.AddPersona(team, nil, "other", mustName(t, "Other"), domain.RoleBuilder, domain.PersonaBrief{}, teamAt)

		var conflict *domain.ConflictError
		require.ErrorAs(t, err, &conflict)
		require.Equal(t, "The office has no free desk.", conflict.Reason)
	})

	t.Run("exactly one persona still holds the host role", func(t *testing.T) {
		team, _ := withCeleste(t)

		requireOneHost(t, team)
	})
}

func TestSwapHost(t *testing.T) {
	t.Run("the named persona becomes the host and the old host takes the given role", func(t *testing.T) {
		team, _ := withCeleste(t)

		swap, err := domain.SwapHost(team, "celeste", domain.RoleQA, teamAt)

		require.NoError(t, err)
		require.Equal(t, domain.RoleHost, swap.NewHost.Role())
		require.Equal(t, domain.RoleQA, swap.OldHost.Role())
		require.Equal(t, domain.PersonaID("erlich"), swap.OldHost.ID())
		require.Equal(t, "Erlich", swap.OldHost.Name().String())
		require.Len(t, swap.Events, 2)
		after := []domain.Persona{swap.NewHost, swap.OldHost}
		requireOneHost(t, after)
	})

	t.Run("refused for a role of host, an unknown role, an unknown persona and the sitting host", func(t *testing.T) {
		team, _ := withCeleste(t)

		_, hostRole := domain.SwapHost(team, "celeste", domain.RoleHost, teamAt)
		_, unknownRole := domain.SwapHost(team, "celeste", domain.Role("janitor"), teamAt)
		_, unknown := domain.SwapHost(team, "nobody", domain.RolePM, teamAt)
		_, already := domain.SwapHost(team, "erlich", domain.RolePM, teamAt)

		require.ErrorIs(t, hostRole, domain.ErrInvalid)
		require.ErrorIs(t, unknownRole, domain.ErrInvalid)
		require.ErrorIs(t, unknown, domain.ErrNotFound)
		require.ErrorIs(t, already, domain.ErrConflict)
	})

	t.Run("a host with a message waiting is a wait the roster service keeps, and the swap itself is allowed", func(t *testing.T) {
		team, _ := withCeleste(t)
		text, err := domain.ParsePrompt("hello")
		require.NoError(t, err)
		busy, _ := team[0].Enqueue("11111111-1111-4111-8111-111111111111", text, teamAt)
		team[0] = busy

		swap, err := domain.SwapHost(team, "celeste", domain.RolePM, teamAt)

		require.NoError(t, err)
		require.Len(t, swap.OldHost.Queued(), 1, "the old host keeps the message")
	})

	t.Run("refused while the host has goal suggestions waiting, so the demoted persona stays restorable", func(t *testing.T) {
		team, _ := withCeleste(t)
		brief, err := domain.ParseBrief("Add a logo")
		require.NoError(t, err)
		suggesting, _, err := team[0].SuggestGoal("22222222-2222-4222-8222-222222222222", brief, "", teamAt)
		require.NoError(t, err)
		team[0] = suggesting

		_, err = domain.SwapHost(team, "celeste", domain.RolePM, teamAt)

		require.ErrorIs(t, err, domain.ErrConflict)
	})
}

func TestSetBrief(t *testing.T) {
	_, celeste := withCeleste(t)

	t.Run("a custom persona's brief changes and clears", func(t *testing.T) {
		changed, events, err := celeste.SetBrief(mustBrief(t, "New text."), teamAt)
		require.NoError(t, err)
		require.Len(t, events, 1)
		require.Equal(t, "New text.", changed.Brief().String())

		cleared, _, err := changed.SetBrief(domain.PersonaBrief{}, teamAt)
		require.NoError(t, err)
		require.Empty(t, cleared.Brief().String())
	})

	t.Run("an unchanged brief writes no event", func(t *testing.T) {
		_, events, err := celeste.SetBrief(celeste.Brief(), teamAt)

		require.NoError(t, err)
		require.Empty(t, events)
	})

	t.Run("a pack persona has a brief too", func(t *testing.T) {
		gilfoyle, events, err := domain.Cast()[8].SetBrief(mustBrief(t, "Read the Go guide first."), teamAt)

		require.NoError(t, err)
		require.Equal(t, "Read the Go guide first.", gilfoyle.Brief().String())
		require.Equal(t, []domain.Event{domain.PersonaBriefSet{PersonaID: "gilfoyle", Brief: mustBrief(t, "Read the Go guide first."), At: teamAt}}, events)
	})
}

func TestPersona_OwnSetupIsOffForTheCastAndForANewPersonaAndTheSwitchWritesOneEventPerChange(t *testing.T) {
	_, celeste := withCeleste(t)
	for _, p := range append(domain.Cast(), celeste) {
		require.False(t, p.OwnSetup(), p.ID())
	}

	on, events, err := celeste.SetOwnSetup(true, teamAt)
	require.NoError(t, err)
	require.True(t, on.OwnSetup())
	require.Equal(t, []domain.Event{domain.PersonaSetupSet{PersonaID: "celeste", OwnSetup: true, At: teamAt}}, events)
	_, again, err := on.SetOwnSetup(true, teamAt)
	require.NoError(t, err)
	require.Empty(t, again)
	restored, err := domain.RestorePersona(on.Snapshot())
	require.NoError(t, err)
	require.True(t, restored.OwnSetup())
	off, events, err := on.SetOwnSetup(false, teamAt)
	require.NoError(t, err)
	require.False(t, off.OwnSetup())
	require.Equal(t, []domain.Event{domain.PersonaSetupSet{PersonaID: "celeste", At: teamAt}}, events)
}

func TestRestorePersona_KeepsTheBrief(t *testing.T) {
	_, celeste := withCeleste(t)

	restored, err := domain.RestorePersona(celeste.Snapshot())

	require.NoError(t, err)
	require.Equal(t, celeste, restored)
}

func TestStrandedRole(t *testing.T) {
	team := domain.Cast()
	gilfoyle := team[8]
	dinesh := team[3]

	role, stranded := domain.StrandedRole(team, gilfoyle, domain.RoleQA)
	require.True(t, stranded)
	require.Equal(t, domain.RoleReviewer, role)

	_, takenByTheOldHost := domain.StrandedRole(team, gilfoyle, domain.RoleReviewer)
	require.False(t, takenByTheOldHost)
	_, anotherBuilder := domain.StrandedRole(team, dinesh, domain.RoleQA)
	require.False(t, anotherBuilder, "four other builders remain")
}
