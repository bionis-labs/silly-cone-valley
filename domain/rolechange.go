package domain

import "time"

type PersonaRolePending struct {
	PersonaID PersonaID
	Role      Role
	At        time.Time
}

func (PersonaRolePending) EventName() string { return "persona.role_pending" }

func (e PersonaRolePending) OccurredAt() time.Time { return e.At }

type PersonaRoleDropped struct {
	PersonaID PersonaID
	Reason    DropReason
	At        time.Time
}

func (PersonaRoleDropped) EventName() string { return "persona.role_dropped" }

func (e PersonaRoleDropped) OccurredAt() time.Time { return e.At }

func (p Persona) RoleChange() (Role, bool) { return p.roleChange, p.roleChange != "" }

func (p Persona) CheckRoleChange(to Role) error {
	switch {
	case to == RoleHost:
		return invalid("role", "cannot be host here. Use Make host on their card")
	case p.Dismissed():
		return conflict(p.name.String() + " was already sent home. Hire them to bring them back.")
	case p.role == RoleHost:
		return conflict(p.name.String() + " is the host. Make another persona host first.")
	case p.hostSwap != "":
		return conflict(p.name.String() + " is waiting to become the host. Cancel that first.")
	case p.goingHome:
		return conflict(p.name.String() + " is waiting to go home. Cancel that first.")
	}
	return nil
}

func (p Persona) WaitForRole(to Role, at time.Time) (Persona, []Event) {
	if p.roleChange == to {
		return p, nil
	}
	p.roleChange = to
	return p, []Event{PersonaRolePending{PersonaID: p.id, Role: to, At: at}}
}

func (p Persona) DropRoleChange(reason DropReason, at time.Time) (Persona, []Event) {
	if p.roleChange == "" {
		return p, nil
	}
	p.roleChange = ""
	return p, []Event{PersonaRoleDropped{PersonaID: p.id, Reason: reason, At: at}}
}
