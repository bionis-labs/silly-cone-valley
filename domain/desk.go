package domain

import (
	"slices"
	"strings"
	"time"
)

type DeskID string

const HostDesk DeskID = "pitch-deck"

type deskRow struct {
	id    DeskID
	owner PersonaID
	host  bool
	spare bool
}

var deskRows = []deskRow{
	{id: HostDesk, host: true},
	{id: "stealth-garage-1-1", owner: "dinesh"},
	{id: "stealth-garage-1-2", owner: "jared"},
	{id: "stealth-garage-1-3", owner: "jianyang"},
	{id: "stealth-garage-1-4", owner: "monica"},
	{id: "stealth-garage-2-1", owner: "richard"},
	{id: "stealth-garage-2-2", owner: "bighead"},
	{id: "stealth-garage-2-3", owner: "carla"},
	{id: "stealth-garage-2-4", owner: "gabe"},
	{id: "stealth-garage-3-1", owner: "gwart"},
	{id: "stealth-garage-3-2", owner: "russ"},
	{id: "stealth-garage-3-3", owner: "john"},
	{id: "goethe", owner: "gilfoyle"},
	{id: "bansuri", owner: "laurie"},
	{id: "fife", owner: "laflamme"},
	{id: "stealth-garage-3-4", spare: true},
	{id: "stealth-garage-1-5", owner: "becky"},
	{id: "stealth-garage-2-5", owner: "danny"},
	{id: "stealth-garage-3-5", spare: true},
}

func Desks() []DeskID {
	ids := make([]DeskID, 0, len(deskRows))
	for _, row := range deskRows {
		ids = append(ids, row.id)
	}
	return ids
}

func DeskMarkers() []string {
	markers := make([]string, 0, len(deskRows))
	for _, row := range deskRows {
		switch {
		case row.host:
			markers = append(markers, string(row.id)+" host")
		case row.spare:
			markers = append(markers, string(row.id)+" spare")
		default:
			markers = append(markers, string(row.id)+" "+string(row.owner))
		}
	}
	return markers
}

func ParseDesk(s string) (DeskID, error) {
	if !DeskID(s).Known() {
		return "", invalid("desk", "is not a known desk")
	}
	return DeskID(s), nil
}

const maxDeskIDLength = 64

func RestoreDesk(s string) (DeskID, error) {
	if s == "" {
		return "", nil
	}
	if len(s) > maxDeskIDLength {
		return "", invalid("desk", "is too long")
	}
	for _, part := range strings.Split(s, "-") {
		if part == "" || strings.ContainsFunc(part, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
			return "", invalid("desk", "may only contain lowercase letters, digits and single hyphens")
		}
	}
	return DeskID(s), nil
}

func (d DeskID) String() string { return string(d) }

func (d DeskID) Known() bool {
	return slices.ContainsFunc(deskRows, func(row deskRow) bool { return row.id == d })
}

func ownDeskOf(id PersonaID) (DeskID, bool) {
	i := slices.IndexFunc(deskRows, func(row deskRow) bool { return row.owner == id })
	if i < 0 {
		return "", false
	}
	return deskRows[i].id, true
}

func AssignDesks(roster []Persona) map[PersonaID]DeskID {
	sitters := slices.DeleteFunc(slices.Clone(roster), func(p Persona) bool { return p.Dismissed() })
	seats := map[PersonaID]DeskID{}
	claimed := map[DeskID]bool{}
	sit := func(p Persona, desk DeskID) {
		seats[p.id] = desk
		claimed[desk] = true
	}
	if host, ok := HostOf(sitters); ok {
		sit(host, HostDesk)
	}
	for _, p := range sitters {
		if _, seated := seats[p.id]; !seated && p.desk != "" && p.desk != HostDesk && p.desk.Known() && !claimed[p.desk] {
			sit(p, p.desk)
		}
	}
	for _, p := range sitters {
		if _, seated := seats[p.id]; seated {
			continue
		}
		if own, ok := ownDeskOf(p.id); ok && !claimed[own] {
			sit(p, own)
		}
	}
	onRoster := func(id PersonaID) bool {
		return slices.ContainsFunc(sitters, func(p Persona) bool { return p.id == id })
	}
	var spare, vacated, absent []DeskID
	for _, row := range deskRows {
		switch {
		case claimed[row.id] || row.host:
		case row.spare:
			spare = append(spare, row.id)
		case onRoster(row.owner):
			vacated = append(vacated, row.id)
		default:
			absent = append(absent, row.id)
		}
	}
	queue := slices.Concat(spare, vacated, absent)
	for _, p := range sitters {
		if _, seated := seats[p.id]; !seated && len(queue) > 0 {
			seats[p.id], queue = queue[0], queue[1:]
		}
	}
	return seats
}

func (p Persona) Desk() DeskID { return p.desk }

func (p Persona) SetDesk(to DeskID, at time.Time) (Persona, []Event) {
	if p.desk == to {
		return p, nil
	}
	from := p.desk
	p.desk = to
	return p, []Event{PersonaDeskSet{PersonaID: p.id, From: from, To: to, At: at}}
}

func sitterAt(floor []Persona, seats map[PersonaID]DeskID, desk DeskID, except PersonaID) (Persona, bool) {
	i := slices.IndexFunc(floor, func(p Persona) bool { return p.id != except && seats[p.id] == desk })
	if i < 0 {
		return Persona{}, false
	}
	return floor[i], true
}

func SetPersonaDesk(floor, dismissed []Persona, id PersonaID, to DeskID, at time.Time) (Persona, []Event, error) {
	i := slices.IndexFunc(floor, func(p Persona) bool { return p.id == id })
	if i < 0 {
		if j := slices.IndexFunc(dismissed, func(p Persona) bool { return p.id == id }); j >= 0 {
			return Persona{}, nil, conflict(dismissed[j].name.String() + " was sent home.")
		}
		return Persona{}, nil, NotFound("persona", id)
	}
	target := floor[i]
	switch {
	case target.role == RoleHost:
		return Persona{}, nil, conflict("The host sits at the host desk.")
	case to == HostDesk:
		return Persona{}, nil, conflict("That is the host's desk.")
	case target.desk == to && to == "":
		return Persona{}, nil, conflict(target.name.String() + " already has an automatic desk.")
	case target.desk == to:
		return Persona{}, nil, conflict(target.name.String() + " already has that desk.")
	}
	if to != "" {
		if holder, taken := sitterAt(floor, AssignDesks(floor), to, id); taken {
			return Persona{}, nil, conflict(holder.name.String() + " sits there. Swap with them instead.")
		}
	}
	moved, events := target.SetDesk(to, at)
	return moved, events, nil
}

func SwapPersonaDesks(floor, dismissed []Persona, a, b PersonaID, at time.Time) ([]Persona, []Event, error) {
	if a == b {
		return nil, nil, conflict("Pick two different people to swap.")
	}
	pick := func(id PersonaID) (Persona, error) {
		i := slices.IndexFunc(floor, func(p Persona) bool { return p.id == id })
		if i < 0 {
			if j := slices.IndexFunc(dismissed, func(p Persona) bool { return p.id == id }); j >= 0 {
				return Persona{}, conflict(dismissed[j].name.String() + " was sent home.")
			}
			return Persona{}, NotFound("persona", id)
		}
		if floor[i].role == RoleHost {
			return Persona{}, conflict("The host sits at the host desk.")
		}
		return floor[i], nil
	}
	first, err := pick(a)
	if err != nil {
		return nil, nil, err
	}
	second, err := pick(b)
	if err != nil {
		return nil, nil, err
	}
	seats := AssignDesks(floor)
	deskA, hasA := seats[a]
	deskB, hasB := seats[b]
	switch {
	case !hasA:
		return nil, nil, conflict(first.name.String() + " has no desk to swap.")
	case !hasB:
		return nil, nil, conflict(second.name.String() + " has no desk to swap.")
	}
	first, eventsA := first.SetDesk(deskB, at)
	second, eventsB := second.SetDesk(deskA, at)
	return []Persona{first, second}, slices.Concat(eventsA, eventsB), nil
}

func checkDeskForHire(floor []Persona, desk DeskID) error {
	if desk == "" {
		return nil
	}
	if desk == HostDesk {
		return conflict("That is the host's desk.")
	}
	if holder, taken := sitterAt(floor, AssignDesks(floor), desk, ""); taken {
		return conflict(holder.name.String() + " sits there. Pick a free desk.")
	}
	return nil
}

type DeskPin struct {
	ID   PersonaID
	Desk DeskID
}

func PinBystanders(before, after []Persona, named ...PersonaID) []DeskPin {
	seatsBefore := AssignDesks(before)
	current := slices.Clone(after)
	var pins []DeskPin
	for {
		seats := AssignDesks(current)
		moved := false
		for i, p := range current {
			was, seated := seatsBefore[p.id]
			if !seated || slices.Contains(named, p.id) || p.Dismissed() || seats[p.id] == was || p.desk == was {
				continue
			}
			current[i], _ = p.SetDesk(was, time.Time{})
			pins = append(pins, DeskPin{ID: p.id, Desk: was})
			moved = true
		}
		if !moved {
			return pins
		}
	}
}
