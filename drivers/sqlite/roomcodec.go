package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type roomPayload struct {
	RoomID string `json:"room_id"`
}

func (p roomPayload) roomIdentity() string { return p.RoomID }

type roomTriggerPayload struct {
	Kind        string `json:"kind"`
	TaskID      string `json:"task_id"`
	OtherTaskID string `json:"other_task_id"`
	GoalID      string `json:"goal_id"`
	ProjectID   string `json:"project_id"`
	Attempt     int    `json:"attempt"`
}

func roomTriggerPayloadOf(t domain.RoomTrigger) roomTriggerPayload {
	return roomTriggerPayload{string(t.Kind), t.TaskID.String(), t.OtherTaskID.String(), t.GoalID.String(), string(t.ProjectID), t.Attempt}
}

func (p roomTriggerPayload) trigger() domain.RoomTrigger {
	return domain.RoomTrigger{
		Kind: domain.RoomTriggerKind(p.Kind), TaskID: domain.TaskID(p.TaskID), OtherTaskID: domain.TaskID(p.OtherTaskID),
		GoalID: domain.GoalID(p.GoalID), ProjectID: domain.ProjectID(p.ProjectID), Attempt: p.Attempt,
	}
}

type roomOpenedPayload struct {
	roomPayload
	Trigger   roomTriggerPayload `json:"trigger"`
	Parties   []string           `json:"parties"`
	Moderator string             `json:"moderator"`
	Topic     string             `json:"topic"`
	Facts     string             `json:"facts"`
	State     string             `json:"state"`
	Ending    string             `json:"ending"`
}

type roomSaidPayload struct {
	roomPayload
	Turn      int      `json:"turn"`
	Part      string   `json:"part"`
	PersonaID string   `json:"persona_id"`
	RunID     string   `json:"run_id"`
	Round     int      `json:"round"`
	Stance    string   `json:"stance"`
	Text      string   `json:"text"`
	Rationale string   `json:"rationale"`
	Refs      []string `json:"refs,omitempty"`
}

type roomTurnFailedPayload struct {
	roomPayload
	Turn   int    `json:"turn"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type roomDecidedPayload struct {
	roomPayload
	Decision  string `json:"decision"`
	Rationale string `json:"rationale"`
	By        string `json:"by"`
	Replaces  string `json:"replaces"`
}

type roomEscalatedPayload struct {
	roomPayload
	Reason string `json:"reason"`
}

type roomClosedPayload struct {
	roomPayload
	By     string `json:"by"`
	Reason string `json:"reason"`
}

func encodeRoomEvent(e domain.Event) (any, bool) {
	room, ok := domain.RoomOf(e)
	if !ok {
		return nil, false
	}
	scope := roomPayload{RoomID: room.String()}
	switch e := e.(type) {
	case domain.RoomOpened:
		return roomOpenedPayload{scope, roomTriggerPayloadOf(e.Trigger), []string{e.Parties[0].String(), e.Parties[1].String()}, e.Moderator.String(), e.Topic, e.Facts, string(e.State), e.Ending}, true
	case domain.RoomSaid:
		return roomSaidPayload{scope, e.Turn, string(e.Part), e.Persona.String(), e.Run.String(), e.Round, string(e.Stance), e.Text, e.Rationale, orNil(e.Refs)}, true
	case domain.RoomTurnFailed:
		return roomTurnFailedPayload{scope, e.Turn, e.Run.String(), e.Reason}, true
	case domain.RoomDecided:
		return roomDecidedPayload{scope, e.Decision, e.Rationale, string(e.By), e.Replaces}, true
	case domain.RoomEscalated:
		return roomEscalatedPayload{scope, e.Reason}, true
	case domain.RoomClosed:
		return roomClosedPayload{scope, string(e.By), e.Reason}, true
	}
	return nil, false
}

var roomDecoders = map[string]decoder{
	"room.opened":      decodeRoom(roomOpened),
	"room.said":        decodeRoom(roomSaid),
	"room.turn_failed": decodeRoom(roomTurnFailed),
	"room.decided":     decodeRoom(roomDecided),
	"room.escalated":   decodeRoom(roomEscalated),
	"room.closed":      decodeRoom(roomClosed),
}

func decodeRoomEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := roomDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

type roomScoped interface{ roomIdentity() string }

func decodeRoom[P roomScoped](build func(p P, s domain.RoomScope, at time.Time) (domain.Event, error)) decoder {
	return func(payload string, at time.Time) (domain.Event, error) {
		p, err := decodePayload[P](payload)
		if err != nil {
			return nil, err
		}
		id, err := domain.ParseRoomID(p.roomIdentity())
		if err != nil {
			return nil, err
		}
		return build(p, domain.RoomScope{RoomID: id}, at)
	}
}

func roomOpened(p roomOpenedPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	if len(p.Parties) != 2 {
		return nil, domain.ErrInvalid
	}
	return domain.RoomOpened{
		RoomScope: s, Trigger: p.Trigger.trigger(), Parties: [2]domain.PersonaID{domain.PersonaID(p.Parties[0]), domain.PersonaID(p.Parties[1])},
		Moderator: domain.PersonaID(p.Moderator), Topic: p.Topic, Facts: p.Facts, State: domain.RoomState(p.State), Ending: p.Ending, At: at,
	}, nil
}

func roomSaid(p roomSaidPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	return domain.RoomSaid{
		RoomScope: s, Turn: p.Turn, Part: domain.RoomPart(p.Part), Persona: domain.PersonaID(p.PersonaID), Run: domain.RunID(p.RunID), Round: p.Round,
		Stance: domain.RoomStance(p.Stance), Text: p.Text, Rationale: p.Rationale, Refs: orNil(p.Refs), At: at,
	}, nil
}

func roomTurnFailed(p roomTurnFailedPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	return domain.RoomTurnFailed{RoomScope: s, Turn: p.Turn, Run: domain.RunID(p.RunID), Reason: p.Reason, At: at}, nil
}

func roomDecided(p roomDecidedPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	return domain.RoomDecided{RoomScope: s, Decision: p.Decision, Rationale: p.Rationale, By: domain.RoomActor(p.By), Replaces: p.Replaces, At: at}, nil
}

func roomEscalated(p roomEscalatedPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	return domain.RoomEscalated{RoomScope: s, Reason: p.Reason, At: at}, nil
}

func roomClosed(p roomClosedPayload, s domain.RoomScope, at time.Time) (domain.Event, error) {
	return domain.RoomClosed{RoomScope: s, By: domain.RoomActor(p.By), Reason: p.Reason, At: at}, nil
}
