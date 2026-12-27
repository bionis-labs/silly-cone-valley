package domain_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

var updateSeatRule = flag.Bool("update-seatrule", false, "rewrite testdata/seatrule.json from the Go seat rule")

const seatRulePath = "testdata/seatrule.json"

type seatSitter struct {
	ID   string  `json:"id"`
	Role string  `json:"role"`
	Desk *string `json:"desk"`
	Home bool    `json:"home,omitempty"`
}

type seatAnswer struct {
	ID   string  `json:"id"`
	Desk *string `json:"desk"`
}

type seatCase struct {
	Name   string       `json:"name"`
	Roster []seatSitter `json:"roster"`
	Seats  []seatAnswer `json:"seats"`
}

func sitter(id, role string) seatSitter { return seatSitter{ID: id, Role: role} }

func pinnedAt(s seatSitter, desk string) seatSitter {
	s.Desk = &desk
	return s
}

func home(s seatSitter) seatSitter {
	s.Home = true
	return s
}

func castSitters() []seatSitter {
	var out []seatSitter
	for _, p := range domain.Cast() {
		out = append(out, sitter(p.ID().String(), p.Role().String()))
	}
	return out
}

func castWithRole(id, role string) []seatSitter {
	all := castSitters()
	for i := range all {
		if all[i].ID == id {
			all[i].Role = role
		}
	}
	return all
}

func newcomers(n int) []seatSitter {
	var out []seatSitter
	for i := range n {
		out = append(out, sitter("guest-"+string(rune('a'+i)), "pm"))
	}
	return out
}

func seatRuleCases() []seatCase {
	celeste := sitter("celeste", "pm")
	erlichDemoted := func(host string) []seatSitter {
		all := castWithRole("erlich", "pm")
		for i := range all {
			if all[i].ID == host {
				all[i].Role = "host"
			}
		}
		return all
	}
	swapped := castSitters()
	for i := range swapped {
		switch swapped[i].ID {
		case "dinesh":
			swapped[i] = pinnedAt(swapped[i], "stealth-garage-1-2")
		case "jared":
			swapped[i] = pinnedAt(swapped[i], "stealth-garage-1-1")
		}
	}
	return []seatCase{
		{Name: "the default full roster", Roster: castSitters()},
		{Name: "the host alone", Roster: []seatSitter{sitter("erlich", "host")}},
		{Name: "the host and one custom persona sit at the spare desk", Roster: []seatSitter{sitter("erlich", "host"), celeste}},
		{Name: "a custom persona fills the last desk", Roster: append(castSitters(), celeste, sitter("guest-a", "pm"))},
		{Name: "a custom persona made host, the old host demoted", Roster: append(castWithRole("erlich", "pm"), pinnedAt(sitter("celeste", "host"), "stealth-garage-1-1"))},
		{Name: "a pack persona made host, the old host and two custom personas take the spare and the vacated desks", Roster: append(erlichDemoted("richard"), celeste, sitter("guest-a", "pm"))},
		{Name: "a pack persona made host, nobody takes the vacated desk", Roster: erlichDemoted("richard")},
		{Name: "an explicit desk for a custom persona", Roster: []seatSitter{sitter("erlich", "host"), pinnedAt(celeste, "fife")}},
		{Name: "an explicit desk on the desk of a pack persona who is not hired", Roster: []seatSitter{sitter("erlich", "host"), pinnedAt(celeste, "stealth-garage-1-1")}},
		{Name: "a swap leaves both with explicit desks", Roster: swapped},
		{Name: "the spare desk taken on purpose", Roster: append(castSitters(), pinnedAt(celeste, "stealth-garage-3-4"))},
		{Name: "an explicit desk on a hired pack persona's own desk sends them to the spare desk", Roster: append(castSitters()[:3], pinnedAt(celeste, "stealth-garage-1-1"), sitter("dinesh", "builder"))},
		{Name: "an explicit desk of a sent-home persona is ignored", Roster: []seatSitter{sitter("erlich", "host"), home(pinnedAt(celeste, "stealth-garage-1-1")), sitter("dinesh", "builder")}},
		{Name: "the host desk is never an explicit desk of someone else", Roster: []seatSitter{sitter("erlich", "host"), pinnedAt(celeste, "pitch-deck")}},
		{Name: "two explicit claims on one desk: the first in roster order wins", Roster: []seatSitter{sitter("erlich", "host"), pinnedAt(celeste, "bansuri"), pinnedAt(sitter("guest-a", "qa"), "bansuri")}},
		{Name: "personas with no desk of their own take absent desks after the spare desks", Roster: append([]seatSitter{sitter("erlich", "host")}, newcomers(4)...)},
		{Name: "a roster with no host leaves the host desk empty", Roster: []seatSitter{sitter("dinesh", "builder"), celeste}},
		{Name: "the host and custom personas fill every desk", Roster: append([]seatSitter{sitter("erlich", "host")}, newcomers(18)...)},
		{Name: "a pack host, the old host, a custom persona and three guests: the spare desks, then the vacated desk, then the absent desks", Roster: []seatSitter{sitter("richard", "host"), sitter("erlich", "pm"), celeste, sitter("guest-a", "pm"), sitter("guest-b", "pm"), sitter("guest-c", "pm")}},
		{Name: "an explicit desk leaves its own desk vacated and a second pack host vacates another: vacated desks in desk order before absent ones", Roster: []seatSitter{sitter("jared", "host"), pinnedAt(sitter("dinesh", "builder"), "fife"), celeste, sitter("guest-a", "pm"), sitter("guest-b", "pm"), sitter("guest-c", "pm"), sitter("guest-d", "pm")}},
		{Name: "a hired pack persona's own desk is taken by an explicit claim, the absent desks come last", Roster: []seatSitter{sitter("erlich", "host"), sitter("dinesh", "builder"), pinnedAt(celeste, "stealth-garage-1-1"), sitter("guest-a", "pm"), sitter("guest-b", "pm"), sitter("guest-c", "pm")}},
		{Name: "an explicit claim on a booth displaces its pack owner", Roster: []seatSitter{sitter("erlich", "host"), pinnedAt(celeste, "goethe"), sitter("gilfoyle", "reviewer")}},
	}
}

func personasOf(t *testing.T, sitters []seatSitter) []domain.Persona {
	t.Helper()
	var out []domain.Persona
	for _, s := range sitters {
		role, err := domain.ParseRole(s.Role)
		require.NoError(t, err)
		snap := domain.PersonaSnapshot{ID: domain.PersonaID(s.ID), Name: mustName(t, strings.ToUpper(s.ID[:1])+s.ID[1:]), Role: role}
		if s.Desk != nil {
			snap.Desk = domain.DeskID(*s.Desk)
		}
		if s.Home {
			snap.DismissedAt = teamAt
		}
		p, err := domain.RestorePersona(snap)
		require.NoError(t, err)
		out = append(out, p)
	}
	return out
}

func answersOf(t *testing.T, sitters []seatSitter) []seatAnswer {
	t.Helper()
	seats := domain.AssignDesks(personasOf(t, sitters))
	answers := []seatAnswer{}
	for _, s := range sitters {
		if s.Home {
			continue
		}
		answer := seatAnswer{ID: s.ID}
		if desk, ok := seats[domain.PersonaID(s.ID)]; ok {
			answer.Desk = new(desk.String())
		}
		answers = append(answers, answer)
	}
	return answers
}

func TestDesks_AreTheGoldenFileAndTheCapIsTheirNumber(t *testing.T) {
	raw, err := os.ReadFile("testdata/desks.txt")
	require.NoError(t, err)
	want := strings.Split(strings.TrimSpace(string(raw)), "\n")

	require.Equal(t, want, domain.DeskMarkers())
	require.Len(t, domain.Desks(), domain.MaxPersonas)
	require.Equal(t, domain.HostDesk, domain.Desks()[0])
	require.Contains(t, want[0], " host")
}

func TestParseDesk_AcceptsEveryKnownDeskAndNothingElse(t *testing.T) {
	for _, id := range domain.Desks() {
		got, err := domain.ParseDesk(id.String())
		require.NoError(t, err)
		require.Equal(t, id, got)
	}
	for _, bad := range []string{"", "stealth-garage-9-9", "Pitch-Deck", "pitch-deck ", "spare"} {
		_, err := domain.ParseDesk(bad)
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}
}

func TestRestorePersona_ChecksOnlyTheShapeOfADeskSoABinaryThatDoesNotKnowAnIdStillStarts(t *testing.T) {
	future, err := domain.RestorePersona(domain.PersonaSnapshot{ID: "celeste", Name: mustName(t, "Celeste"), Role: domain.RolePM, Desk: "tinfoil-booth"})
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("tinfoil-booth"), future.Desk())
	for _, bad := range []string{"Bullpen-1", "bullpen_1", "bullpen--1", "-bullpen", "bullpen-", "bull pen", strings.Repeat("a", 65)} {
		_, err := domain.RestorePersona(domain.PersonaSnapshot{ID: "celeste", Name: mustName(t, "Celeste"), Role: domain.RolePM, Desk: domain.DeskID(bad)})
		require.ErrorIs(t, err, domain.ErrInvalid, bad)
	}

	none, err := domain.RestorePersona(domain.PersonaSnapshot{ID: "celeste", Name: mustName(t, "Celeste"), Role: domain.RolePM})
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), none.Desk())
	gone, err := domain.RestorePersona(domain.PersonaSnapshot{ID: "celeste", Name: mustName(t, "Celeste"), Role: domain.RolePM, Desk: "fife", DismissedAt: teamAt})
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), gone.Desk(), "a tombstone holds no desk")
}

func TestAssignDesks_SeatsAPersonaWhoseStoredDeskThisBinaryDoesNotKnowAutomatically(t *testing.T) {
	people := personasOf(t, []seatSitter{sitter("erlich", "host"), pinnedAt(sitter("celeste", "pm"), "tinfoil-booth"), pinnedAt(sitter("dinesh", "builder"), "fife")})

	seats := domain.AssignDesks(people)

	require.Equal(t, domain.DeskID("stealth-garage-3-4"), seats["celeste"], "the spare desk, as if she had none")
	require.Equal(t, domain.DeskID("fife"), seats["dinesh"])
	gilfoyle := personasOf(t, []seatSitter{sitter("erlich", "host"), pinnedAt(sitter("gilfoyle", "reviewer"), "tinfoil-booth")})
	require.Equal(t, domain.DeskID("goethe"), domain.AssignDesks(gilfoyle)["gilfoyle"], "the booth's old id is unknown now, so he sits at his own desk, which is its new id")
	pins := domain.PinBystanders(people, people, "nobody")
	require.Empty(t, pins, "nothing moved, nothing to pin")
}

func TestAssignDesks_MatchesTheSharedTableTheFrontendAlsoReads(t *testing.T) {
	cases := seatRuleCases()
	require.GreaterOrEqual(t, len(cases), 15)
	if *updateSeatRule {
		for i := range cases {
			cases[i].Seats = answersOf(t, cases[i].Roster)
		}
		body, err := json.Marshal(cases, jsontext.Multiline(true), json.Deterministic(true))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(seatRulePath, append(body, '\n'), 0o644))
	}
	raw, err := os.ReadFile(seatRulePath)
	require.NoError(t, err)
	var stored []seatCase
	require.NoError(t, json.Unmarshal(raw, &stored))
	require.Len(t, stored, len(cases))
	for i, c := range cases {
		require.Equal(t, c.Name, stored[i].Name)
		require.Equal(t, c.Roster, stored[i].Roster, c.Name)
		require.Equal(t, stored[i].Seats, answersOf(t, c.Roster), c.Name)
	}
}

func TestAssignDesks_ReadsTheRuleOffTheTable(t *testing.T) {
	seatOf := func(c string, id string) string {
		for _, answer := range answersOf(t, findCase(t, c).Roster) {
			if answer.ID == id {
				if answer.Desk == nil {
					return ""
				}
				return *answer.Desk
			}
		}
		t.Fatalf("%s has no %s", c, id)
		return ""
	}

	require.Equal(t, "pitch-deck", seatOf("the default full roster", "erlich"))
	require.Equal(t, "stealth-garage-1-1", seatOf("the default full roster", "dinesh"))
	require.Equal(t, "stealth-garage-3-4", seatOf("the host and one custom persona sit at the spare desk", "celeste"))
	require.Equal(t, "pitch-deck", seatOf("a pack persona made host, nobody takes the vacated desk", "richard"))
	require.Equal(t, "stealth-garage-3-4", seatOf("a pack persona made host, nobody takes the vacated desk", "erlich"))
	require.Equal(t, "stealth-garage-1-2", seatOf("a swap leaves both with explicit desks", "dinesh"))
	require.Equal(t, "stealth-garage-1-1", seatOf("a swap leaves both with explicit desks", "jared"))
	require.Equal(t, "stealth-garage-1-1", seatOf("an explicit desk on a hired pack persona's own desk sends them to the spare desk", "celeste"))
	require.Equal(t, "stealth-garage-3-4", seatOf("an explicit desk on a hired pack persona's own desk sends them to the spare desk", "dinesh"))
	vacatedThenAbsent := "a pack host, the old host, a custom persona and three guests: the spare desks, then the vacated desk, then the absent desks"
	require.Equal(t, "stealth-garage-3-4", seatOf(vacatedThenAbsent, "erlich"))
	require.Equal(t, "stealth-garage-3-5", seatOf(vacatedThenAbsent, "celeste"))
	require.Equal(t, "stealth-garage-2-1", seatOf(vacatedThenAbsent, "guest-a"))
	require.Equal(t, "stealth-garage-1-1", seatOf(vacatedThenAbsent, "guest-b"))
	require.Equal(t, "stealth-garage-1-2", seatOf(vacatedThenAbsent, "guest-c"))
	mixed := "an explicit desk leaves its own desk vacated and a second pack host vacates another: vacated desks in desk order before absent ones"
	require.Equal(t, "fife", seatOf(mixed, "dinesh"))
	require.Equal(t, "stealth-garage-3-4", seatOf(mixed, "celeste"))
	require.Equal(t, "stealth-garage-3-5", seatOf(mixed, "guest-a"))
	require.Equal(t, "stealth-garage-1-1", seatOf(mixed, "guest-b"))
	require.Equal(t, "stealth-garage-1-2", seatOf(mixed, "guest-c"))
	require.Equal(t, "stealth-garage-1-3", seatOf(mixed, "guest-d"))
	taken := "a hired pack persona's own desk is taken by an explicit claim, the absent desks come last"
	require.Equal(t, "stealth-garage-3-4", seatOf(taken, "dinesh"))
	require.Equal(t, "stealth-garage-3-5", seatOf(taken, "guest-a"))
	require.Equal(t, "stealth-garage-1-2", seatOf(taken, "guest-b"))
	require.Equal(t, "stealth-garage-1-3", seatOf(taken, "guest-c"))
	require.Equal(t, "stealth-garage-1-1", seatOf("an explicit desk of a sent-home persona is ignored", "dinesh"))
	require.Equal(t, "stealth-garage-3-4", seatOf("the host desk is never an explicit desk of someone else", "celeste"))
	require.Equal(t, "bansuri", seatOf("two explicit claims on one desk: the first in roster order wins", "celeste"))
	require.Equal(t, "stealth-garage-3-4", seatOf("two explicit claims on one desk: the first in roster order wins", "guest-a"))
	require.Equal(t, "stealth-garage-3-4", seatOf("personas with no desk of their own take absent desks after the spare desks", "guest-a"))
	require.Equal(t, "stealth-garage-3-5", seatOf("personas with no desk of their own take absent desks after the spare desks", "guest-b"))
	require.Equal(t, "stealth-garage-1-1", seatOf("personas with no desk of their own take absent desks after the spare desks", "guest-c"))
	require.Equal(t, "stealth-garage-3-4", seatOf("a roster with no host leaves the host desk empty", "celeste"))
	require.Equal(t, "stealth-garage-1-1", seatOf("a roster with no host leaves the host desk empty", "dinesh"))
	require.Equal(t, "stealth-garage-3-4", seatOf("a pack persona made host, the old host and two custom personas take the spare and the vacated desks", "erlich"))
	require.Equal(t, "stealth-garage-3-5", seatOf("a pack persona made host, the old host and two custom personas take the spare and the vacated desks", "celeste"))
	require.Equal(t, "stealth-garage-2-1", seatOf("a pack persona made host, the old host and two custom personas take the spare and the vacated desks", "guest-a"))
}

func findCase(t *testing.T, name string) seatCase {
	t.Helper()
	i := slices.IndexFunc(seatRuleCases(), func(c seatCase) bool { return c.Name == name })
	require.GreaterOrEqual(t, i, 0, name)
	return seatRuleCases()[i]
}

func deskFloor(t *testing.T, ids ...string) []domain.Persona {
	t.Helper()
	var sitters []seatSitter
	for _, id := range ids {
		role := "builder"
		if id == "erlich" {
			role = "host"
		}
		sitters = append(sitters, sitter(id, role))
	}
	return personasOf(t, sitters)
}

func TestSetPersonaDesk_RefusesEachBadCaseWithAPlainSentence(t *testing.T) {
	floor := deskFloor(t, "erlich", "dinesh", "jared", "guest-a")
	gone, _ := deskFloor(t, "gabe")[0].GoHome(teamAt)

	cases := []struct {
		name    string
		id      domain.PersonaID
		desk    domain.DeskID
		message string
	}{
		{"the host's desk for someone else", "dinesh", domain.HostDesk, "That is the host's desk."},
		{"any desk for the host", "erlich", "stealth-garage-2-1", "The host sits at the host desk."},
		{"clearing the host", "erlich", "", "The host sits at the host desk."},
		{"a desk another persona sits at, automatically", "dinesh", "stealth-garage-1-2", "Jared sits there. Swap with them instead."},
		{"a persona who is not on the floor", "gabe", "stealth-garage-2-1", "Gabe was sent home."},
		{"already automatic", "dinesh", "", "Dinesh already has an automatic desk."},
	}
	for _, c := range cases {
		_, events, err := domain.SetPersonaDesk(floor, []domain.Persona{gone}, c.id, c.desk, teamAt)
		require.ErrorIs(t, err, domain.ErrConflict, c.name)
		require.ErrorContains(t, err, c.message, c.name)
		require.Empty(t, events, c.name)
	}
	_, _, err := domain.SetPersonaDesk(floor, nil, "nobody", "stealth-garage-2-1", teamAt)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestSetPersonaDesk_PinsMovesAndClearsAndARepeatIsRefusedWithoutAnEvent(t *testing.T) {
	floor := deskFloor(t, "erlich", "dinesh", "guest-a")

	pinned, events, err := domain.SetPersonaDesk(floor, nil, "dinesh", "stealth-garage-1-1", teamAt)
	require.NoError(t, err, "the desk a persona sits at now may be pinned")
	require.Equal(t, []domain.Event{domain.PersonaDeskSet{PersonaID: "dinesh", To: "stealth-garage-1-1", At: teamAt}}, events)

	floor = []domain.Persona{floor[0], pinned, floor[2]}
	moved, events, err := domain.SetPersonaDesk(floor, nil, "dinesh", "fife", teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("fife"), moved.Desk())
	require.Equal(t, []domain.Event{domain.PersonaDeskSet{PersonaID: "dinesh", From: "stealth-garage-1-1", To: "fife", At: teamAt}}, events)

	floor = []domain.Persona{floor[0], moved, floor[2]}
	_, events, err = domain.SetPersonaDesk(floor, nil, "dinesh", "fife", teamAt)
	require.ErrorContains(t, err, "Dinesh already has that desk.")
	require.Empty(t, events)

	cleared, events, err := domain.SetPersonaDesk(floor, nil, "dinesh", "", teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), cleared.Desk())
	require.Equal(t, []domain.Event{domain.PersonaDeskSet{PersonaID: "dinesh", From: "fife", At: teamAt}}, events)
}

func TestSwapPersonaDesks_ExchangesTheCurrentDesksWhetherAutomaticOrExplicitAndLeavesBothExplicit(t *testing.T) {
	floor := personasOf(t, []seatSitter{sitter("erlich", "host"), sitter("dinesh", "builder"), pinnedAt(sitter("guest-a", "pm"), "bansuri"), sitter("jared", "pm"), sitter("guest-b", "pm")})

	both, events, err := domain.SwapPersonaDesks(floor, nil, "dinesh", "jared", teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("stealth-garage-1-2"), both[0].Desk())
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), both[1].Desk())
	require.Equal(t, []domain.Event{
		domain.PersonaDeskSet{PersonaID: "dinesh", To: "stealth-garage-1-2", At: teamAt},
		domain.PersonaDeskSet{PersonaID: "jared", To: "stealth-garage-1-1", At: teamAt},
	}, events, "two automatic personas")

	both, events, err = domain.SwapPersonaDesks(floor, nil, "guest-a", "dinesh", teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), both[0].Desk())
	require.Equal(t, domain.DeskID("bansuri"), both[1].Desk())
	require.Equal(t, []domain.Event{
		domain.PersonaDeskSet{PersonaID: "guest-a", From: "bansuri", To: "stealth-garage-1-1", At: teamAt},
		domain.PersonaDeskSet{PersonaID: "dinesh", To: "bansuri", At: teamAt},
	}, events, "one explicit, one automatic")

	pinned, _ := floor[1].SetDesk("stealth-garage-1-1", teamAt)
	floor[1] = pinned
	both, _, err = domain.SwapPersonaDesks(floor, nil, "dinesh", "guest-a", teamAt)
	require.NoError(t, err)
	require.Equal(t, []domain.DeskID{"bansuri", "stealth-garage-1-1"}, []domain.DeskID{both[0].Desk(), both[1].Desk()}, "both explicit")
}

func TestSwapPersonaDesks_RefusesTheHostATombstoneOneselfAnUnknownAndLeavesNothingChanged(t *testing.T) {
	floor := deskFloor(t, "erlich", "dinesh", "jared")
	gone, _ := deskFloor(t, "gabe")[0].GoHome(teamAt)

	_, events, host := domain.SwapPersonaDesks(floor, nil, "erlich", "dinesh", teamAt)
	_, _, hostSecond := domain.SwapPersonaDesks(floor, nil, "dinesh", "erlich", teamAt)
	_, _, tombstone := domain.SwapPersonaDesks(floor, []domain.Persona{gone}, "dinesh", "gabe", teamAt)
	_, _, self := domain.SwapPersonaDesks(floor, nil, "dinesh", "dinesh", teamAt)
	_, _, unknown := domain.SwapPersonaDesks(floor, nil, "dinesh", "nobody", teamAt)

	require.ErrorContains(t, host, "The host sits at the host desk.")
	require.ErrorContains(t, hostSecond, "The host sits at the host desk.")
	require.ErrorContains(t, tombstone, "Gabe was sent home.")
	require.ErrorContains(t, self, "Pick two different people to swap.")
	require.ErrorIs(t, unknown, domain.ErrNotFound)
	require.Empty(t, events)
}

func TestHirePersona_WithADeskRefusesTheHostDeskAndAnOccupiedDeskAndSeatsTheNewcomer(t *testing.T) {
	floor := deskFloor(t, "erlich", "dinesh")

	_, _, hostDesk := domain.HirePersona(floor, nil, "jared", domain.HostDesk, teamAt)
	_, _, occupied := domain.HirePersona(floor, nil, "jared", "stealth-garage-1-1", teamAt)
	fresh, events, err := domain.HirePersona(floor, nil, "jared", "fife", teamAt)

	require.ErrorContains(t, hostDesk, "That is the host's desk.")
	require.ErrorContains(t, occupied, "Dinesh sits there. Pick a free desk.")
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("fife"), fresh.Desk())
	require.Equal(t, []domain.Event{fresh.Created(teamAt), domain.PersonaDeskSet{PersonaID: "jared", To: "fife", At: teamAt}}, events)

	away, _ := deskFloor(t, "gabe")[0].GoHome(teamAt)
	back, events, err := domain.HirePersona(floor, []domain.Persona{away}, "gabe", "stealth-garage-3-4", teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID("stealth-garage-3-4"), back.Desk())
	require.Len(t, events, 2)
	require.IsType(t, domain.PersonaRehired{}, events[0])
}

func TestHirePersona_TheHostTemplateWithADeskIsRefusedWithTheHostSentence(t *testing.T) {
	floor := personasOf(t, []seatSitter{sitter("dinesh", "builder")})

	_, events, err := domain.HirePersona(floor, nil, "erlich", "fife", teamAt)

	require.ErrorContains(t, err, "The host sits at the host desk.")
	require.Empty(t, events)
	_, _, plain := domain.HirePersona(floor, nil, "erlich", "", teamAt)
	require.NoError(t, plain, "the host template without a desk is hired as before")
}

func TestGoHomeAndMakeHost_ClearTheDesk(t *testing.T) {
	team := personasOf(t, []seatSitter{sitter("erlich", "host"), pinnedAt(sitter("dinesh", "builder"), "fife"), pinnedAt(sitter("jared", "pm"), "bansuri")})

	home, events := team[1].GoHome(teamAt)
	require.Equal(t, domain.DeskID(""), home.Desk())
	require.Equal(t, []domain.Event{domain.PersonaDismissed{PersonaID: "dinesh", At: teamAt}}, events)

	swap, err := domain.SwapHost(team, "jared", domain.RolePM, teamAt)
	require.NoError(t, err)
	require.Equal(t, domain.DeskID(""), swap.NewHost.Desk(), "the host sits at the host desk")
	require.Equal(t, domain.DeskID(""), swap.OldHost.Desk(), "the old host has no explicit desk and lands on the next free one")
	require.Contains(t, swap.Events, domain.Event(domain.PersonaDeskSet{PersonaID: "jared", From: "bansuri", At: teamAt}))
	seats := domain.AssignDesks([]domain.Persona{swap.OldHost, swap.NewHost, team[1]})
	require.Equal(t, domain.HostDesk, seats["jared"])
	require.Equal(t, domain.DeskID("fife"), seats["dinesh"])
	require.Equal(t, domain.DeskID("stealth-garage-3-4"), seats["erlich"])
}

func TestPinBystanders_PinsOnlyWhoWouldMoveAtTheDeskTheySitAtNow(t *testing.T) {
	before := personasOf(t, []seatSitter{sitter("erlich", "host"), sitter("celeste", "pm")})
	dinesh := personasOf(t, []seatSitter{sitter("dinesh", "builder")})[0]

	pins := domain.PinBystanders(before, append(slices.Clone(before), dinesh), "dinesh")

	require.Empty(t, pins, "Celeste keeps the spare desk when Dinesh arrives at his own")

	absent := personasOf(t, []seatSitter{sitter("erlich", "host"), sitter("celeste", "pm"), sitter("ada", "pm"), sitter("guest-a", "pm"), sitter("guest-b", "pm")})
	hired := personasOf(t, []seatSitter{sitter("dinesh", "builder")})[0]
	pins = domain.PinBystanders(absent, append(slices.Clone(absent), hired), "dinesh")
	require.Equal(t, []domain.DeskPin{{ID: "guest-a", Desk: "stealth-garage-1-1"}, {ID: "guest-b", Desk: "stealth-garage-1-2"}}, pins, "guest-a sat on Dinesh's own desk, which he would now take, and guest-b would slide up behind him; Celeste on the spare desk is untouched")
	require.Equal(t, domain.DeskID("stealth-garage-1-1"), domain.AssignDesks(absent)["guest-a"])
}

func TestPinBystanders_PinsTheSecondPassTooWhenAPinMovesSomeoneElse(t *testing.T) {
	before := personasOf(t, []seatSitter{
		sitter("erlich", "host"), sitter("richard", "builder"), sitter("guest-1", "pm"), pinnedAt(sitter("laurie", "builder"), "fife"),
		pinnedAt(sitter("guest-3", "pm"), "bansuri"), pinnedAt(sitter("guest-4", "pm"), "fife"), pinnedAt(sitter("monica", "builder"), "stealth-garage-3-4"),
		pinnedAt(sitter("gilfoyle", "builder"), "stealth-garage-3-3"), sitter("guest-7", "pm"),
	})
	seatsBefore := domain.AssignDesks(before)
	after := slices.Clone(before)
	after[6], _ = after[6].GoHome(teamAt)

	pins := domain.PinBystanders(before, after, "monica")

	require.GreaterOrEqual(t, len(pins), 2, "the first pin moves another persona, who needs a pin of their own")
	for _, pin := range pins {
		i := slices.IndexFunc(after, func(p domain.Persona) bool { return p.ID() == pin.ID })
		after[i], _ = after[i].SetDesk(pin.Desk, teamAt)
	}
	seatsAfter := domain.AssignDesks(after)
	for id, desk := range seatsBefore {
		if id != "monica" {
			require.Equal(t, desk, seatsAfter[id], "%s did not move", id)
		}
	}
}

func TestAssignDesks_PropertyNoTwoOnOneDeskEveryoneSeatedUpToSixteenTheHostAtTheHostDesk(t *testing.T) {
	desks := domain.Desks()
	cast := domain.Cast()
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, seed+1))
		var sitters []seatSitter
		pool := slices.Clone(cast)
		rng.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		count := 2 + rng.IntN(domain.MaxPersonas-1)
		for len(sitters) < count {
			if len(pool) > 0 && rng.IntN(2) == 0 {
				sitters = append(sitters, sitter(pool[0].ID().String(), "builder"))
				pool = pool[1:]
				continue
			}
			sitters = append(sitters, sitter("guest-"+string(rune('a'+len(sitters))), "pm"))
		}
		sitters[0].Role = "host"
		personas := personasOf(t, sitters)
		for step := range 12 {
			seats := domain.AssignDesks(personas)
			seen := map[domain.DeskID]domain.PersonaID{}
			for _, p := range personas {
				desk, seated := seats[p.ID()]
				require.True(t, seated, "seed %d step %d: %s has a desk", seed, step, p.ID())
				require.NotContains(t, seen, desk, "seed %d step %d", seed, step)
				seen[desk] = p.ID()
			}
			require.Equal(t, domain.HostDesk, seats[personas[0].ID()])
			a, b := personas[1+rng.IntN(len(personas)-1)], personas[1+rng.IntN(len(personas)-1)]
			next := slices.Clone(personas)
			switch rng.IntN(3) {
			case 0:
				if moved, _, err := domain.SwapPersonaDesks(personas, nil, a.ID(), b.ID(), teamAt); err == nil {
					for _, m := range moved {
						next[slices.IndexFunc(next, func(p domain.Persona) bool { return p.ID() == m.ID() })] = m
					}
					for _, p := range personas {
						if p.ID() != a.ID() && p.ID() != b.ID() {
							require.Equal(t, seats[p.ID()], domain.AssignDesks(next)[p.ID()], "seed %d step %d: a swap moves only the two", seed, step)
						}
					}
				}
			case 1:
				if moved, _, err := domain.SetPersonaDesk(personas, nil, a.ID(), desks[rng.IntN(len(desks))], teamAt); err == nil {
					next[slices.IndexFunc(next, func(p domain.Persona) bool { return p.ID() == moved.ID() })] = moved
				}
			default:
				if moved, _, err := domain.SetPersonaDesk(personas, nil, a.ID(), "", teamAt); err == nil {
					next[slices.IndexFunc(next, func(p domain.Persona) bool { return p.ID() == moved.ID() })] = moved
				}
			}
			personas = next
		}
	}
}
