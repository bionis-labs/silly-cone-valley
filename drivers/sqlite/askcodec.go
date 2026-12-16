package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type askOpenedPayload struct {
	AskID     string      `json:"ask_id"`
	Kind      string      `json:"kind"`
	PersonaID string      `json:"persona_id"`
	RunID     string      `json:"run_id"`
	TaskID    string      `json:"task_id,omitzero"`
	GoalID    string      `json:"goal_id,omitzero"`
	RoomID    string      `json:"room_id,omitzero"`
	AskedIn   string      `json:"asked_in"`
	Body      askBodyJSON `json:"body"`
	Why       string      `json:"why"`
	Blocking  bool        `json:"blocking"`
	DecideBy  string      `json:"decide_by,omitzero"`
	To        string      `json:"to,omitzero"`
}

type askAnsweredPayload struct {
	AskID   string        `json:"ask_id"`
	Answers []askPickJSON `json:"answers,omitzero"`
	Verdict string        `json:"verdict,omitzero"`
	Note    string        `json:"note"`
	By      string        `json:"by,omitzero"`
}

type askDismissedPayload struct {
	AskID string `json:"ask_id"`
	Note  string `json:"note"`
}

type askWithdrawnPayload struct {
	AskID  string `json:"ask_id"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type askDeliveredPayload struct {
	AskID     string `json:"ask_id"`
	RunID     string `json:"run_id"`
	Route     string `json:"route"`
	PersonaID string `json:"persona_id,omitzero"`
}

func encodeAskEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.AskOpened:
		return askOpenedPayload{
			AskID: e.AskID.String(), Kind: string(e.Kind), PersonaID: e.PersonaID.String(), RunID: e.RunID.String(), TaskID: e.TaskID.String(), GoalID: e.GoalID.String(), RoomID: e.RoomID.String(),
			AskedIn: string(e.AskedIn), Body: askBodyOf(e.Body), Why: e.Why, Blocking: e.Blocking, DecideBy: timeText(e.DecideBy), To: string(e.To),
		}, true
	case domain.AskAnswered:
		return askAnsweredPayload{AskID: e.AskID.String(), Answers: askPicksOf(e.Answers), Verdict: string(e.Verdict), Note: e.Note, By: e.By.String()}, true
	case domain.AskDismissed:
		return askDismissedPayload{AskID: e.AskID.String(), Note: e.Note}, true
	case domain.AskWithdrawn:
		return askWithdrawnPayload{AskID: e.AskID.String(), RunID: e.RunID.String(), Reason: e.Reason}, true
	case domain.AskDelivered:
		return askDeliveredPayload{AskID: e.AskID.String(), RunID: e.RunID.String(), Route: string(e.Route), PersonaID: e.Persona.String()}, true
	}
	return nil, false
}

var askDecoders = map[string]decoder{
	"ask.opened":    decodeAskOpened,
	"ask.answered":  decodeAskAnswered,
	"ask.dismissed": decodeAskDismissed,
	"ask.withdrawn": decodeAskWithdrawn,
	"ask.delivered": decodeAskDelivered,
}

func decodeAskEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := askDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

func decodeAskOpened(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[askOpenedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseAskID(p.AskID)
	if err != nil {
		return nil, err
	}
	kind, err := domain.ParseAskKind(p.Kind)
	if err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	in, err := domain.ParseAskedIn(p.AskedIn)
	if err != nil {
		return nil, err
	}
	decideBy, err := parseTimeText(p.DecideBy)
	if err != nil {
		return nil, err
	}
	var to domain.Role
	if p.To != "" {
		if to, err = domain.ParseRole(p.To); err != nil {
			return nil, err
		}
	}
	return domain.AskOpened{
		AskID: id, Kind: kind, PersonaID: persona, RunID: domain.RunID(p.RunID), TaskID: domain.TaskID(p.TaskID), GoalID: domain.GoalID(p.GoalID), RoomID: domain.RoomID(p.RoomID),
		AskedIn: in, Body: p.Body.domain(), Why: p.Why, Blocking: p.Blocking, DecideBy: decideBy, To: to, At: at,
	}, nil
}

func decodeAskAnswered(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[askAnsweredPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseAskID(p.AskID)
	if err != nil {
		return nil, err
	}
	return domain.AskAnswered{AskID: id, Answers: askPicksFrom(p.Answers), Verdict: domain.AskVerdict(p.Verdict), Note: p.Note, By: domain.PersonaID(p.By), At: at}, nil
}

func decodeAskDismissed(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[askDismissedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseAskID(p.AskID)
	if err != nil {
		return nil, err
	}
	return domain.AskDismissed{AskID: id, Note: p.Note, At: at}, nil
}

func decodeAskWithdrawn(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[askWithdrawnPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseAskID(p.AskID)
	if err != nil {
		return nil, err
	}
	return domain.AskWithdrawn{AskID: id, RunID: domain.RunID(p.RunID), Reason: p.Reason, At: at}, nil
}

func decodeAskDelivered(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[askDeliveredPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseAskID(p.AskID)
	if err != nil {
		return nil, err
	}
	route, err := domain.ParseAskRoute(p.Route)
	if err != nil {
		return nil, err
	}
	return domain.AskDelivered{AskID: id, RunID: domain.RunID(p.RunID), Route: route, Persona: domain.PersonaID(p.PersonaID), At: at}, nil
}
