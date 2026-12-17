package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestParsePersonaID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		valid bool
	}{
		{"plain", "erlich", true},
		{"with digit and hyphen", "builder-2", true},
		{"empty", "", false},
		{"uppercase", "Erlich", false},
		{"space", "big head", false},
		{"too long", strings.Repeat("a", 33), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := domain.ParsePersonaID(tt.input)
			if tt.valid {
				require.NoError(t, err)
				require.Equal(t, tt.input, id.String())
				return
			}
			require.ErrorIs(t, err, domain.ErrInvalid)
		})
	}
}

func TestParseName(t *testing.T) {
	name, err := domain.ParseName("  Jian-Yang  ")
	require.NoError(t, err)
	require.Equal(t, "Jian-Yang", name.String())

	for _, bad := range []string{"", "   ", "tab\there", strings.Repeat("é", 41)} {
		_, err := domain.ParseName(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, "input %q", bad)
	}
}

func TestParseName_ReportsTheField(t *testing.T) {
	_, err := domain.ParseName("")
	ve, ok := errors.AsType[*domain.ValidationError](err)
	require.True(t, ok)
	require.Equal(t, "name", ve.Field)
}

func TestParseRole(t *testing.T) {
	role, err := domain.ParseRole("builder")
	require.NoError(t, err)
	require.Equal(t, domain.RoleBuilder, role)

	_, err = domain.ParseRole("wizard")
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestRoles_ListEveryRoleAndHandOutACopy(t *testing.T) {
	roles := domain.Roles()
	require.Len(t, roles, 11)
	for _, role := range roles {
		parsed, err := domain.ParseRole(role.String())
		require.NoError(t, err)
		require.Equal(t, role, parsed)
	}

	roles[0] = domain.RoleUX

	require.Equal(t, domain.RoleHost, domain.Roles()[0])
}

func TestPersona_RenameReturnsANewPersonaAndAnEvent(t *testing.T) {
	id, _ := domain.ParsePersonaID("richard")
	before, _ := domain.ParseName("Richard")
	after, _ := domain.ParseName("Rich")
	persona := domain.NewPersona(id, before, domain.RoleArchitect)
	at := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	renamed, events := persona.Rename(after, at)
	require.Len(t, events, 1)
	event, ok := events[0].(domain.PersonaUpdated)
	require.True(t, ok)

	require.Equal(t, "Richard", persona.Name().String())
	require.Equal(t, "Rich", renamed.Name().String())
	require.Equal(t, domain.RoleArchitect, renamed.Role())
	require.Equal(t, "persona.updated", event.EventName())
	require.Equal(t, at, event.OccurredAt())
	require.Equal(t, before, event.From)
	require.Equal(t, after, event.To)
}

func TestPersona_CreatedCarriesItsIdentity(t *testing.T) {
	persona := domain.Cast()[0]
	at := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

	event := persona.Created(at)

	require.Equal(t, "persona.created", event.EventName())
	require.Equal(t, persona.ID(), event.PersonaID)
	require.Equal(t, persona.Name(), event.Name)
	require.Equal(t, persona.Role(), event.Role)
	require.Equal(t, at, event.OccurredAt())
}

func TestCast_HasTheFifteenPersonasWithValidIdentities(t *testing.T) {
	team := domain.Cast()
	require.Len(t, team, 15)

	seen := map[domain.PersonaID]bool{}
	for _, p := range team {
		_, err := domain.ParsePersonaID(p.ID().String())
		require.NoError(t, err, "id %s", p.ID())
		_, err = domain.ParseName(p.Name().String())
		require.NoError(t, err, "name %s", p.Name())
		_, err = domain.ParseRole(p.Role().String())
		require.NoError(t, err, "role %s", p.Role())
		require.False(t, seen[p.ID()], "duplicate id %s", p.ID())
		seen[p.ID()] = true
	}
}

func TestPersona_AConversationStartsOnceAndEndsOnceAndRenamingKeepsIt(t *testing.T) {
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Dinesh")
	require.NoError(t, err)
	persona := domain.NewPersona("dinesh", name, domain.RoleBuilder)
	require.Empty(t, persona.Conversation())

	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	started, event, err := persona.StartConversation(session, at)
	require.NoError(t, err)
	require.Equal(t, session, started.Conversation())
	require.Equal(t, []domain.Event{domain.ConversationStarted{PersonaID: "dinesh", Session: session, At: at}}, event)

	_, _, err = started.StartConversation(session, at)
	require.ErrorIs(t, err, domain.ErrConflict)

	renamed, _ := started.Rename(name, at)
	require.Equal(t, session, renamed.Conversation())

	ended, endedEvents := started.EndConversation(at)
	require.Empty(t, ended.Conversation())
	require.Equal(t, []domain.Event{domain.ConversationEnded{PersonaID: "dinesh", Session: session, At: at}}, endedEvents)

	_, endedAgain := ended.EndConversation(at)
	require.Empty(t, endedAgain, "a persona with no conversation has nothing to end")
}

func TestPersona_MessagesQueueInOrderAndLeaveAsTheyAreDelivered(t *testing.T) {
	at := time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	persona := domain.NewPersona("erlich", name, domain.RoleHost)
	first, err := domain.ParseMessageID("11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	second, err := domain.ParseMessageID("22222222-2222-4222-8222-222222222222")
	require.NoError(t, err)
	hello, err := domain.ParsePrompt("hello")
	require.NoError(t, err)
	again, err := domain.ParsePrompt("again")
	require.NoError(t, err)

	queued, event := persona.Enqueue(first, hello, at)
	require.Equal(t, []domain.Event{domain.MessageQueued{PersonaID: "erlich", MessageID: first, Text: "hello", At: at}}, event)
	queued, _ = queued.Enqueue(second, again, at)
	require.Empty(t, persona.Queued(), "the persona it was queued on is unchanged")
	require.Equal(t, []domain.QueuedMessage{{ID: first, Text: hello, At: at}, {ID: second, Text: again, At: at}}, queued.Queued())

	rest, delivered, err := queued.Deliver(first, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.MessageDelivered{PersonaID: "erlich", MessageID: first, RunID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", At: at}}, delivered)
	require.Equal(t, []domain.QueuedMessage{{ID: second, Text: again, At: at}}, rest.Queued())

	empty, _, err := rest.Deliver(second, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.Equal(t, persona, empty, "a drained queue leaves the persona as it was")
	_, _, err = empty.Deliver(second, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestPersona_OnlyTheHostSuggestsGoalsAndEachSuggestionLeavesWhenTheOwnerAnswersIt(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	host := domain.NewPersona("erlich", name, domain.RoleHost)
	builder := domain.NewPersona("dinesh", name, domain.RoleBuilder)
	first, err := domain.ParseSuggestionID("11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	second, err := domain.ParseSuggestionID("22222222-2222-4222-8222-222222222222")
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a logo to the landing page")
	require.NoError(t, err)

	suggested, event, err := host.SuggestGoal(first, brief, "", at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.GoalSuggested{PersonaID: "erlich", SuggestionID: first, Brief: "Add a logo to the landing page", At: at}}, event)
	suggested, _, err = suggested.SuggestGoal(second, brief, "", at)
	require.NoError(t, err)
	chosen, chosenEvent, err := host.SuggestGoal(first, brief, "project-1", at)
	require.NoError(t, err)
	require.Equal(t, domain.ProjectID("project-1"), chosen.Suggestions()[0].Project)
	require.Equal(t, []domain.Event{domain.GoalSuggested{PersonaID: "erlich", SuggestionID: first, Brief: "Add a logo to the landing page", ProjectID: "project-1", At: at}}, chosenEvent)
	require.Empty(t, host.Suggestions(), "the persona it was suggested on is unchanged")
	require.Len(t, suggested.Suggestions(), 2)
	_, _, err = builder.SuggestGoal(first, brief, "", at)
	require.ErrorIs(t, err, domain.ErrConflict)

	rest, resolved, err := suggested.AcceptSuggestion(first, "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.SuggestionResolved{PersonaID: "erlich", SuggestionID: first, Outcome: domain.SuggestionAccepted, GoalID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", At: at}}, resolved)
	require.Equal(t, []domain.GoalSuggestion{{ID: second, Brief: brief, At: at}}, rest.Suggestions())
	_, _, err = rest.DismissSuggestion(first, at)
	require.ErrorIs(t, err, domain.ErrNotFound)
	dismissed, resolved, err := rest.DismissSuggestion(second, at)
	require.NoError(t, err)
	require.Equal(t, []domain.Event{domain.SuggestionResolved{PersonaID: "erlich", SuggestionID: second, Outcome: domain.SuggestionDismissed, At: at}}, resolved)
	require.Empty(t, dismissed.Suggestions())
}

func TestPersona_AcceptingASuggestionNeedsTheGoalItStarted(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	id, err := domain.ParseSuggestionID("11111111-1111-4111-8111-111111111111")
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a logo")
	require.NoError(t, err)
	suggested, _, err := domain.NewPersona("erlich", name, domain.RoleHost).SuggestGoal(id, brief, "", at)
	require.NoError(t, err)

	same, events, err := suggested.AcceptSuggestion(id, "", at)

	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, events)
	require.Equal(t, suggested, same)
}

func TestRestorePersona_ASnapshotOfEveryShapeSurvivesAndTheImpossibleOnesAreRefused(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	hello, err := domain.ParsePrompt("hello")
	require.NoError(t, err)
	brief, err := domain.ParseBrief("Add a logo")
	require.NoError(t, err)
	session, err := domain.ParseSessionID("0b6c3a52-6f0e-4b53-9a53-1d7d2f1c9e01")
	require.NoError(t, err)
	host := domain.NewPersona("erlich", name, domain.RoleHost)
	host, _, err = host.StartConversation(session, at)
	require.NoError(t, err)
	host, _ = host.Enqueue("11111111-1111-4111-8111-111111111111", hello, at)
	host, _, err = host.SuggestGoal("22222222-2222-4222-8222-222222222222", brief, "", at)
	require.NoError(t, err)

	for name, persona := range map[string]domain.Persona{"a bare persona": domain.NewPersona("dinesh", name, domain.RoleBuilder), "a busy host": host} {
		restored, err := domain.RestorePersona(persona.Snapshot())

		require.NoError(t, err, name)
		require.Equal(t, persona, restored, name)
	}

	suggestions := func(n int, role domain.Role) domain.PersonaSnapshot {
		s := domain.PersonaSnapshot{ID: "erlich", Name: name, Role: role}
		for i := range n {
			s.Suggestions = append(s.Suggestions, domain.GoalSuggestion{ID: domain.SuggestionID(strconv.Itoa(i + 1)), Brief: brief, At: at})
		}
		return s
	}
	cases := map[string]domain.PersonaSnapshot{
		"six suggestions waiting":      suggestions(6, domain.RoleHost),
		"a builder with a suggestion":  suggestions(1, domain.RoleBuilder),
		"the same suggestion twice":    {ID: "erlich", Name: name, Role: domain.RoleHost, Suggestions: []domain.GoalSuggestion{{ID: "1", Brief: brief}, {ID: "1", Brief: brief}}},
		"a suggestion without a brief": {ID: "erlich", Name: name, Role: domain.RoleHost, Suggestions: []domain.GoalSuggestion{{ID: "1"}}},
		"the same message twice":       {ID: "erlich", Name: name, Role: domain.RoleHost, Queue: []domain.QueuedMessage{{ID: "1", Text: hello}, {ID: "1", Text: hello}}},
		"a message without a text":     {ID: "erlich", Name: name, Role: domain.RoleHost, Queue: []domain.QueuedMessage{{ID: "1"}}},
		"no name":                      {ID: "erlich", Role: domain.RoleHost},
		"an unknown role":              {ID: "erlich", Name: name, Role: "wizard"},
		"a bad id":                     {ID: "Er Lich", Name: name, Role: domain.RoleHost},
	}
	for name, snapshot := range cases {
		_, err := domain.RestorePersona(snapshot)

		require.ErrorIs(t, err, domain.ErrInvalid, name)
	}
}

func TestPersona_AHostHasAtMostFiveSuggestionsWaiting(t *testing.T) {
	at := time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)
	name, err := domain.ParseName("Erlich")
	require.NoError(t, err)
	host := domain.NewPersona("erlich", name, domain.RoleHost)
	brief, err := domain.ParseBrief("Add a logo")
	require.NoError(t, err)
	ids := []string{"11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444", "55555555-5555-4555-8555-555555555555", "66666666-6666-4666-8666-666666666666"}
	for i, raw := range ids {
		id, err := domain.ParseSuggestionID(raw)
		require.NoError(t, err)
		var next domain.Persona
		next, _, err = host.SuggestGoal(id, brief, "", at)
		if i < 5 {
			require.NoError(t, err)
			host = next
			continue
		}
		require.ErrorIs(t, err, domain.ErrConflict)
	}
}
