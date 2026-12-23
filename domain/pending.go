package domain

import (
	"slices"
	"time"
)

type DropReason string

const (
	DropCancelled DropReason = "cancelled"
	DropReplaced  DropReason = "replaced"
	DropSentHome  DropReason = "sent_home"
	DropHired     DropReason = "hired"
	DropMadeHost  DropReason = "made_host"
	DropRefused   DropReason = "refused"
)

var dropReasons = []DropReason{DropCancelled, DropReplaced, DropSentHome, DropHired, DropMadeHost, DropRefused}

func ParseDropReason(s string) (DropReason, error) {
	if r := DropReason(s); slices.Contains(dropReasons, r) {
		return r, nil
	}
	return "", invalid("reason", "is not a reason the engine drops a pending change for")
}

func (r DropReason) String() string { return string(r) }

type PersonaSendHomePending struct {
	PersonaID PersonaID
	At        time.Time
}

func (PersonaSendHomePending) EventName() string { return "persona.send_home_pending" }

func (e PersonaSendHomePending) OccurredAt() time.Time { return e.At }

type PersonaSendHomeDropped struct {
	PersonaID PersonaID
	Reason    DropReason
	At        time.Time
}

func (PersonaSendHomeDropped) EventName() string { return "persona.send_home_dropped" }

func (e PersonaSendHomeDropped) OccurredAt() time.Time { return e.At }

type PersonaHostSwapPending struct {
	PersonaID   PersonaID
	OldHostRole Role
	At          time.Time
}

func (PersonaHostSwapPending) EventName() string { return "persona.host_swap_pending" }

func (e PersonaHostSwapPending) OccurredAt() time.Time { return e.At }

type PersonaHostSwapDropped struct {
	PersonaID PersonaID
	Reason    DropReason
	Note      string
	At        time.Time
}

func (PersonaHostSwapDropped) EventName() string { return "persona.host_swap_dropped" }

func (e PersonaHostSwapDropped) OccurredAt() time.Time { return e.At }

func (p Persona) GoingHome() bool { return p.goingHome }

func (p Persona) HostSwap() (Role, bool) { return p.hostSwap, p.hostSwap != "" }

func (p Persona) ChangeWaits() bool { return p.goingHome || p.hostSwap != "" || p.roleChange != "" }

func (p Persona) WaitToGoHome(at time.Time) (Persona, []Event) {
	if p.goingHome || p.Dismissed() {
		return p, nil
	}
	p, dropped := p.DropRoleChange(DropSentHome, at)
	p.goingHome = true
	return p, append(dropped, PersonaSendHomePending{PersonaID: p.id, At: at})
}

func (p Persona) StayOnFloor(reason DropReason, at time.Time) (Persona, []Event) {
	if !p.goingHome {
		return p, nil
	}
	p.goingHome = false
	return p, []Event{PersonaSendHomeDropped{PersonaID: p.id, Reason: reason, At: at}}
}

func (p Persona) WaitToHost(oldHostRole Role, at time.Time) (Persona, []Event) {
	if p.hostSwap == oldHostRole || p.role == RoleHost || p.Dismissed() {
		return p, nil
	}
	p, dropped := p.DropRoleChange(DropMadeHost, at)
	p.hostSwap = oldHostRole
	return p, append(dropped, PersonaHostSwapPending{PersonaID: p.id, OldHostRole: oldHostRole, At: at})
}

func (p Persona) DropHostSwap(reason DropReason, note string, at time.Time) (Persona, []Event) {
	if p.hostSwap == "" {
		return p, nil
	}
	p.hostSwap = ""
	return p, []Event{PersonaHostSwapDropped{PersonaID: p.id, Reason: reason, Note: note, At: at}}
}

func (p Persona) CancelPending(at time.Time) (Persona, []Event, error) {
	switch {
	case p.Dismissed():
		return p, nil, conflict(p.name.String() + " was already sent home. Hire them to bring them back.")
	case !p.ChangeWaits():
		return p, nil, conflict("Nothing is waiting for " + p.name.String() + " any more.")
	}
	p, kept := p.StayOnFloor(DropCancelled, at)
	p, dropped := p.DropHostSwap(DropCancelled, "", at)
	p, unchanged := p.DropRoleChange(DropCancelled, at)
	return p, slices.Concat(kept, dropped, unchanged), nil
}

func PendingHostSwap(team []Persona) (Persona, bool) {
	i := slices.IndexFunc(team, func(p Persona) bool { return p.hostSwap != "" })
	if i < 0 {
		return Persona{}, false
	}
	return team[i], true
}

func CheckHostSwap(team []Persona, to PersonaID, oldHostRole Role) (current, incoming Persona, err error) {
	current, incoming, err = swapPair(team, to, oldHostRole)
	if err != nil {
		return Persona{}, Persona{}, err
	}
	if role, stranded := StrandedRole(team, incoming, oldHostRole); stranded {
		r := role.String()
		return Persona{}, Persona{}, conflict(incoming.name.String() + " is the only " + r + ". Pick " + r + " for " + current.name.String() + ", or add another " + r + " first.")
	}
	return current, incoming, nil
}
