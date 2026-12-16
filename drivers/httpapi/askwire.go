package httpapi

import (
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type askOptionDTO struct {
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview"`
}

type askItemDTO struct {
	Header      string         `json:"header"`
	Question    string         `json:"question"`
	Options     []askOptionDTO `json:"options"`
	Recommended []string       `json:"recommended"`
	MultiSelect bool           `json:"multi_select"`
}

type askBodyDTO struct {
	Questions []askItemDTO `json:"questions"`
	Title     string       `json:"title"`
	Plan      string       `json:"plan"`
}

type askPickDTO struct {
	Picked []string `json:"picked"`
	Other  string   `json:"other"`
}

type askOpenedData struct {
	AskID     string     `json:"ask_id"`
	Kind      string     `json:"kind"`
	PersonaID string     `json:"persona_id"`
	RunID     string     `json:"run_id"`
	TaskID    string     `json:"task_id"`
	GoalID    string     `json:"goal_id"`
	RoomID    string     `json:"room_id"`
	AskedIn   string     `json:"asked_in"`
	Body      askBodyDTO `json:"body"`
	Why       string     `json:"why"`
	Blocking  bool       `json:"blocking"`
	DecideBy  *string    `json:"decide_by"`
	To        string     `json:"to"`
}

type askAnsweredData struct {
	AskID   string       `json:"ask_id"`
	Answers []askPickDTO `json:"answers"`
	Verdict string       `json:"verdict"`
	Note    string       `json:"note"`
	By      string       `json:"by"`
}

type askDismissedData struct {
	AskID string `json:"ask_id"`
	Note  string `json:"note"`
}

type askWithdrawnData struct {
	AskID  string `json:"ask_id"`
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type askDeliveredData struct {
	AskID     string `json:"ask_id"`
	RunID     string `json:"run_id"`
	Route     string `json:"route"`
	PersonaID string `json:"persona_id"`
}

type askAnswerDTO struct {
	Answers []askPickDTO `json:"answers"`
	Verdict string       `json:"verdict"`
	Note    string       `json:"note"`
	At      string       `json:"at"`
	By      string       `json:"by"`
}

type askColleagueDTO struct {
	Role     string       `json:"role"`
	HandedTo string       `json:"handed_to"`
	HandedAt *string      `json:"handed_at"`
	Waits    string       `json:"waits"`
	Busy     []askBusyDTO `json:"busy"`
}

type askBusyDTO struct {
	Name    string `json:"name"`
	Doing   string `json:"doing"`
	Project string `json:"project"`
}

type askDeliveryDTO struct {
	State string  `json:"state"`
	RunID string  `json:"run_id"`
	Route string  `json:"route"`
	At    *string `json:"at"`
}

type askDTO struct {
	ID        string           `json:"id"`
	Kind      string           `json:"kind"`
	PersonaID string           `json:"persona_id"`
	RunID     string           `json:"run_id"`
	TaskID    string           `json:"task_id"`
	GoalID    string           `json:"goal_id"`
	RoomID    string           `json:"room_id"`
	AskedIn   string           `json:"asked_in"`
	Place     string           `json:"place"`
	Body      askBodyDTO       `json:"body"`
	Why       string           `json:"why"`
	Blocking  bool             `json:"blocking"`
	DecideBy  *string          `json:"decide_by"`
	AskedAt   string           `json:"asked_at"`
	State     string           `json:"state"`
	Answer    *askAnswerDTO    `json:"answer"`
	Withdrawn string           `json:"withdrawn_reason"`
	Delivery  askDeliveryDTO   `json:"delivery"`
	GoesTo    string           `json:"goes_to"`
	Colleague *askColleagueDTO `json:"colleague"`
}

type asksResponse struct {
	AsOfSeq      uint64   `json:"as_of_seq"`
	Open         []askDTO `json:"open"`
	PastDeadline []askDTO `json:"past_deadline"`
	Recent       []askDTO `json:"recent"`
}

func askBodyDTOOf(b domain.AskBody) askBodyDTO {
	out := askBodyDTO{Questions: []askItemDTO{}, Title: b.Title, Plan: b.Plan}
	for _, item := range b.Items {
		dto := askItemDTO{Header: item.Header, Question: item.Question, Options: []askOptionDTO{}, Recommended: slices.Concat([]string{}, item.Recommended), MultiSelect: item.MultiSelect}
		for _, o := range item.Options {
			dto.Options = append(dto.Options, askOptionDTO(o))
		}
		out.Questions = append(out.Questions, dto)
	}
	return out
}

func askPickDTOsOf(picks []domain.AskPick) []askPickDTO {
	out := []askPickDTO{}
	for _, p := range picks {
		out = append(out, askPickDTO{Picked: slices.Concat([]string{}, p.Picked), Other: p.Other})
	}
	return out
}

func optionalStamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	return new(t.UTC().Format(time.RFC3339Nano))
}

func askEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.AskOpened:
		return askOpenedData{
			AskID: e.AskID.String(), Kind: string(e.Kind), PersonaID: e.PersonaID.String(), RunID: e.RunID.String(), TaskID: e.TaskID.String(), GoalID: e.GoalID.String(), RoomID: e.RoomID.String(),
			AskedIn: string(e.AskedIn), Body: askBodyDTOOf(e.Body), Why: e.Why, Blocking: e.Blocking, DecideBy: optionalStamp(e.DecideBy), To: e.To.String(),
		}, true
	case domain.AskAnswered:
		return askAnsweredData{AskID: e.AskID.String(), Answers: askPickDTOsOf(e.Answers), Verdict: string(e.Verdict), Note: e.Note, By: e.By.String()}, true
	case domain.AskDismissed:
		return askDismissedData{AskID: e.AskID.String(), Note: e.Note}, true
	case domain.AskWithdrawn:
		return askWithdrawnData{AskID: e.AskID.String(), RunID: e.RunID.String(), Reason: e.Reason}, true
	case domain.AskDelivered:
		return askDeliveredData{AskID: e.AskID.String(), RunID: e.RunID.String(), Route: string(e.Route), PersonaID: e.Persona.String()}, true
	}
	return nil, false
}
