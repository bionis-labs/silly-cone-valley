package domain

import "slices"

type Engagement string

const (
	EngagementNone       Engagement = ""
	EngagementInRoom     Engagement = "in_room"
	EngagementModerating Engagement = "moderating"
	EngagementResumable  Engagement = "resumable"
	EngagementAssigned   Engagement = "assigned"
	EngagementBound      Engagement = "bound"
)

func (e Engagement) HoldsSendHome() bool {
	return e == EngagementInRoom || e == EngagementModerating || e == EngagementResumable
}

func EngagementOf(tasks []Task, rooms []Room, stopped []RunID, id PersonaID) Engagement {
	if slices.ContainsFunc(rooms, func(r Room) bool { return r.state.Live() && (r.parties[0] == id || r.parties[1] == id) }) {
		return EngagementInRoom
	}
	if slices.ContainsFunc(rooms, func(r Room) bool { return r.state.Live() && r.moderator == id }) {
		return EngagementModerating
	}
	assigned, bound := false, false
	for _, t := range tasks {
		switch t.state {
		case TaskStateActive, TaskStateVerifying, TaskStateChangesRequested, TaskStateVerified:
			if t.persona != id {
				break
			}
			if t.state == TaskStateActive && slices.Contains(stopped, t.run) {
				return EngagementResumable
			}
			assigned = true
			continue
		case TaskStateDraft, TaskStateDone, TaskStateCancelled:
			continue
		}
		if hold := HoldOfTask(rooms, t); (hold.Kind == RoomHoldResume || hold.Kind == RoomHoldBound) && hold.Persona == id {
			bound = true
		}
	}
	switch {
	case assigned:
		return EngagementAssigned
	case bound:
		return EngagementBound
	}
	return EngagementNone
}
