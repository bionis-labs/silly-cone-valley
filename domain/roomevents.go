package domain

import "time"

type RoomScope struct{ RoomID RoomID }

func (s RoomScope) RoomIdentity() RoomID { return s.RoomID }

func RoomOf(e Event) (RoomID, bool) {
	scoped, ok := e.(interface{ RoomIdentity() RoomID })
	if !ok {
		return "", false
	}
	return scoped.RoomIdentity(), true
}

type RoomOpened struct {
	RoomScope
	Trigger   RoomTrigger
	Parties   [2]PersonaID
	Moderator PersonaID
	Topic     string
	Facts     string
	State     RoomState
	Ending    string
	At        time.Time
}

func (RoomOpened) EventName() string { return "room.opened" }

func (e RoomOpened) OccurredAt() time.Time { return e.At }

type RoomSaid struct {
	RoomScope
	Turn      int
	Part      RoomPart
	Persona   PersonaID
	Run       RunID
	Round     int
	Stance    RoomStance
	Text      string
	Rationale string
	Refs      []string
	At        time.Time
}

func (RoomSaid) EventName() string { return "room.said" }

func (e RoomSaid) OccurredAt() time.Time { return e.At }

type RoomTurnFailed struct {
	RoomScope
	Turn   int
	Run    RunID
	Reason string
	At     time.Time
}

func (RoomTurnFailed) EventName() string { return "room.turn_failed" }

func (e RoomTurnFailed) OccurredAt() time.Time { return e.At }

type RoomDecided struct {
	RoomScope
	Decision  string
	Rationale string
	By        RoomActor
	Replaces  string
	At        time.Time
}

func (RoomDecided) EventName() string { return "room.decided" }

func (e RoomDecided) OccurredAt() time.Time { return e.At }

type RoomEscalated struct {
	RoomScope
	Reason string
	At     time.Time
}

func (RoomEscalated) EventName() string { return "room.escalated" }

func (e RoomEscalated) OccurredAt() time.Time { return e.At }

type RoomClosed struct {
	RoomScope
	By     RoomActor
	Reason string
	At     time.Time
}

func (RoomClosed) EventName() string { return "room.closed" }

func (e RoomClosed) OccurredAt() time.Time { return e.At }
