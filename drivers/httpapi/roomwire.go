package httpapi

import "github.com/bionis-labs/silly-cone-valley/domain"

type roomTriggerData struct {
	Kind        string `json:"kind"`
	TaskID      string `json:"task_id"`
	OtherTaskID string `json:"other_task_id"`
	GoalID      string `json:"goal_id"`
	ProjectID   string `json:"project_id"`
	Attempt     int    `json:"attempt"`
}

type roomOpenedData struct {
	RoomID    string          `json:"room_id"`
	Trigger   roomTriggerData `json:"trigger"`
	Parties   []string        `json:"parties"`
	Moderator string          `json:"moderator"`
	Topic     string          `json:"topic"`
	Facts     string          `json:"facts"`
	State     string          `json:"state"`
	Ending    string          `json:"ending"`
}

type roomSaidData struct {
	RoomID    string   `json:"room_id"`
	Turn      int      `json:"turn"`
	Part      string   `json:"part"`
	PersonaID string   `json:"persona_id"`
	RunID     string   `json:"run_id"`
	Round     int      `json:"round"`
	Stance    string   `json:"stance"`
	Text      string   `json:"text"`
	Rationale string   `json:"rationale"`
	Refs      []string `json:"refs"`
}

type roomTurnFailedData struct {
	RoomID string `json:"room_id"`
	Turn   int    `json:"turn"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type roomDecidedData struct {
	RoomID    string `json:"room_id"`
	Decision  string `json:"decision"`
	Rationale string `json:"rationale"`
	By        string `json:"by"`
	Replaces  string `json:"replaces"`
}

type roomEscalatedData struct {
	RoomID string `json:"room_id"`
	Reason string `json:"reason"`
}

type roomClosedData struct {
	RoomID string `json:"room_id"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

func roomEventData(e domain.Event) (any, bool) {
	id, ok := domain.RoomOf(e)
	if !ok {
		return nil, false
	}
	room := id.String()
	switch e := e.(type) {
	case domain.RoomOpened:
		t := e.Trigger
		trigger := roomTriggerData{string(t.Kind), t.TaskID.String(), t.OtherTaskID.String(), t.GoalID.String(), string(t.ProjectID), t.Attempt}
		return roomOpenedData{room, trigger, []string{e.Parties[0].String(), e.Parties[1].String()}, e.Moderator.String(), e.Topic, e.Facts, string(e.State), e.Ending}, true
	case domain.RoomSaid:
		return roomSaidData{room, e.Turn, string(e.Part), e.Persona.String(), e.Run.String(), e.Round, string(e.Stance), e.Text, e.Rationale, e.Refs}, true
	case domain.RoomTurnFailed:
		return roomTurnFailedData{room, e.Turn, e.Run.String(), e.Reason}, true
	case domain.RoomDecided:
		return roomDecidedData{room, e.Decision, e.Rationale, string(e.By), e.Replaces}, true
	case domain.RoomEscalated:
		return roomEscalatedData{room, e.Reason}, true
	case domain.RoomClosed:
		return roomClosedData{room, string(e.By), e.Reason}, true
	}
	return nil, false
}
