package domain

import (
	"slices"
	"time"
)

const MaxPersonas = 18

func IsPack(id PersonaID) bool {
	return slices.ContainsFunc(Cast(), func(p Persona) bool { return p.id == id })
}

func HostOf(team []Persona) (Persona, bool) {
	i := slices.IndexFunc(team, func(p Persona) bool { return p.role == RoleHost })
	if i < 0 {
		return Persona{}, false
	}
	return team[i], true
}

func reservedID(id PersonaID) bool {
	if id == "none" {
		return true
	}
	author, err := ParseRecordAuthor(id.String())
	return err != nil || !author.isPersona()
}

func StrandedRole(team []Persona, incoming Persona, oldHostRole Role) (Role, bool) {
	if oldHostRole == incoming.role {
		return "", false
	}
	for _, p := range team {
		if p.id != incoming.id && p.role == incoming.role {
			return "", false
		}
	}
	return incoming.role, true
}

func AddPersona(team, dismissed []Persona, id PersonaID, name Name, role Role, brief PersonaBrief, at time.Time) (Persona, []Event, error) {
	if role == RoleHost {
		return Persona{}, nil, invalid("role", "cannot be host when adding. Add the persona, then use Make host on their card")
	}
	if reservedID(id) {
		return Persona{}, nil, conflict("That id is reserved.")
	}
	if slices.ContainsFunc(slices.Concat(team, dismissed), func(p Persona) bool { return p.id == id }) || IsPack(id) {
		return Persona{}, nil, conflict("There is already a persona with that id.")
	}
	if len(team) >= MaxPersonas {
		return Persona{}, nil, conflict("The office has no free desk.")
	}
	p := NewPersona(id, name, role)
	p.brief = brief
	return p, []Event{p.Created(at)}, nil
}

func castMember(id PersonaID) (Persona, bool) {
	i := slices.IndexFunc(Cast(), func(p Persona) bool { return p.id == id })
	if i < 0 {
		return Persona{}, false
	}
	return Cast()[i], true
}

func HirePersona(floor, dismissed []Persona, id PersonaID, desk DeskID, at time.Time) (Persona, []Event, error) {
	if i := slices.IndexFunc(floor, func(p Persona) bool { return p.id == id }); i >= 0 {
		return Persona{}, nil, conflict(floor[i].name.String() + " is already on the floor.")
	}
	var hired Persona
	rehired := false
	if i := slices.IndexFunc(dismissed, func(p Persona) bool { return p.id == id }); i >= 0 {
		hired, rehired = dismissed[i], true
	} else if member, ok := castMember(id); ok {
		hired = member
	} else {
		return Persona{}, nil, NotFound("persona", id)
	}
	if len(floor) >= MaxPersonas {
		return Persona{}, nil, conflict("The office has no free desk.")
	}
	if _, hasHost := HostOf(floor); hasHost && hired.role == RoleHost {
		return Persona{}, nil, conflict(hired.name.String() + " would be a second host. Make someone else host first.")
	}
	if desk != "" && hired.role == RoleHost {
		return Persona{}, nil, conflict("The host sits at the host desk.")
	}
	if err := checkDeskForHire(floor, desk); err != nil {
		return Persona{}, nil, err
	}
	var events []Event
	if rehired {
		hired, events = hired.Rehire(at)
	} else {
		events = []Event{hired.Created(at)}
	}
	seated, seatEvents := hired.SetDesk(desk, at)
	return seated, append(events, seatEvents...), nil
}

func DismissPersona(floor, dismissed []Persona, id PersonaID, at time.Time) (Persona, []Event, error) {
	i := slices.IndexFunc(floor, func(p Persona) bool { return p.id == id })
	if i < 0 {
		if j := slices.IndexFunc(dismissed, func(p Persona) bool { return p.id == id }); j >= 0 {
			return Persona{}, nil, conflict(dismissed[j].name.String() + " has already been sent home.")
		}
		return Persona{}, nil, NotFound("persona", id)
	}
	target := floor[i]
	if target.role == RoleHost {
		return Persona{}, nil, conflict("Make another persona host first.")
	}
	sent, events := target.GoHome(at)
	return sent, events, nil
}

type HostSwap struct {
	NewHost Persona
	OldHost Persona
	Events  []Event
}

func swapPair(team []Persona, to PersonaID, oldHostRole Role) (current, incoming Persona, err error) {
	if oldHostRole == RoleHost || !slices.Contains(roles, oldHostRole) {
		return Persona{}, Persona{}, invalid("old_host_role", "must be a known role other than host")
	}
	i := slices.IndexFunc(team, func(p Persona) bool { return p.id == to })
	if i < 0 {
		return Persona{}, Persona{}, NotFound("persona", to)
	}
	incoming = team[i]
	current, ok := HostOf(team)
	switch {
	case !ok:
		return Persona{}, Persona{}, conflict("The office has no host to replace.")
	case current.id == incoming.id:
		return Persona{}, Persona{}, conflict(incoming.name.String() + " is already the host.")
	}
	return current, incoming, nil
}

func (p Persona) giveSuggestions(to Persona, at time.Time) (left, heir Persona, gone, moved []Event) {
	for _, g := range p.suggestions {
		gone = append(gone, SuggestionResolved{PersonaID: p.id, SuggestionID: g.ID, Outcome: SuggestionMoved, At: at})
		moved = append(moved, GoalSuggested{PersonaID: to.id, SuggestionID: g.ID, Brief: g.Brief.String(), From: g.From, ProjectID: g.Project, At: at})
	}
	to.suggestions, p.suggestions = slices.Concat(to.suggestions, p.suggestions), nil
	return p, to, gone, moved
}

func SwapHost(team []Persona, to PersonaID, oldHostRole Role, at time.Time) (HostSwap, error) {
	current, incoming, err := swapPair(team, to, oldHostRole)
	if err != nil {
		return HostSwap{}, err
	}
	current, incoming, gone, moved := current.giveSuggestions(incoming, at)
	demoted, down := current.ChangeRole(oldHostRole, at)
	promoted, up := incoming.ChangeRole(RoleHost, at)
	promoted, unseated := promoted.SetDesk("", at)
	promoted, kept := promoted.StayOnFloor(DropMadeHost, at)
	return HostSwap{NewHost: promoted, OldHost: demoted, Events: slices.Concat(gone, down, up, unseated, kept, moved)}, nil
}

func StartingTeam() []Persona {
	host, _ := HostOf(Cast())
	return []Persona{host}
}

func Cast() []Persona {
	members := []struct {
		id   string
		name string
		role Role
	}{
		{"erlich", "Erlich", RoleHost},
		{"richard", "Richard", RoleArchitect},
		{"jared", "Jared", RolePM},
		{"dinesh", "Dinesh", RoleBuilder},
		{"bighead", "Big Head", RoleBuilder},
		{"carla", "Carla", RoleBuilder},
		{"gabe", "Gabe", RoleQA},
		{"gwart", "Gwart", RoleBuilder},
		{"gilfoyle", "Gilfoyle", RoleReviewer},
		{"jianyang", "Jian-Yang", RoleQA},
		{"laurie", "Laurie", RoleResearcher},
		{"russ", "Russ", RoleGrowth},
		{"laflamme", "LaFlamme", RoleLegal},
		{"john", "John", RoleDevops},
		{"monica", "Monica", RoleUX},
		{"danny", "Danny", RoleReviewer},
		{"becky", "Becky", RoleUX},
	}
	team := make([]Persona, 0, len(members))
	for _, m := range members {
		team = append(team, NewPersona(PersonaID(m.id), Name{value: m.name}, m.role))
	}
	return team
}

type Candidate struct {
	Persona   Persona
	Dismissed bool
}

func Hirable(floor, dismissed []Persona) []Candidate {
	onFloor := func(id PersonaID) bool { return slices.ContainsFunc(floor, func(p Persona) bool { return p.id == id }) }
	gone := func(id PersonaID) bool {
		return slices.ContainsFunc(dismissed, func(p Persona) bool { return p.id == id })
	}
	var fresh, back []Candidate
	for _, member := range Cast() {
		if !onFloor(member.id) && !gone(member.id) {
			fresh = append(fresh, Candidate{Persona: member})
		}
	}
	castOrder := func(p Persona) int {
		i := slices.IndexFunc(Cast(), func(m Persona) bool { return m.id == p.id })
		if i < 0 {
			return len(Cast())
		}
		return i
	}
	for _, p := range dismissed {
		back = append(back, Candidate{Persona: p, Dismissed: true})
	}
	slices.SortStableFunc(back, func(a, b Candidate) int { return castOrder(a.Persona) - castOrder(b.Persona) })
	return append(fresh, back...)
}
