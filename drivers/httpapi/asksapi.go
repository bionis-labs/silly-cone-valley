package httpapi

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/asks"
)

type askAnswerPayload struct {
	AskID   string       `json:"ask_id"`
	Answers []askPickDTO `json:"answers"`
	Verdict string       `json:"verdict"`
	Note    string       `json:"note"`
}

const waitsForHire = string(asks.WaitsForHire)

type askDismissPayload struct {
	AskID string `json:"ask_id"`
	Note  string `json:"note"`
}

var askCommands = map[string]commandSpec{
	"ask.answer":  spec(`{"ask_id": "...", "answers": [{"picked": ["label"], "other": "optional"}], "verdict": "approve | send_back, for a plan", "note": "optional"}`, bound((*Server).answerAsk)),
	"ask.dismiss": spec(`{"ask_id": "...", "note": "optional"}`, bound((*Server).dismissAsk)),
}

func (s *Server) answerAsk(ctx context.Context, p askAnswerPayload) (any, error) {
	answer := domain.AskAnswer{Note: p.Note}
	if p.Verdict != "" {
		verdict, err := domain.ParseAskVerdict(p.Verdict)
		if err != nil {
			return nil, err
		}
		answer.Verdict = verdict
	}
	for _, pick := range p.Answers {
		answer.Picks = append(answer.Picks, domain.AskPick{Picked: pick.Picked, Other: pick.Other})
	}
	view, err := s.opts.Asks.Answer(ctx, p.AskID, answer)
	if err != nil {
		return nil, err
	}
	return askDTOOf(view), nil
}

func (s *Server) dismissAsk(ctx context.Context, p askDismissPayload) (any, error) {
	view, err := s.opts.Asks.Dismiss(ctx, p.AskID, p.Note)
	if err != nil {
		return nil, err
	}
	return askDTOOf(view), nil
}

func (s *Server) asksSnapshot(w http.ResponseWriter, r *http.Request) {
	out, err := s.asksWire(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) askSnapshot(w http.ResponseWriter, r *http.Request) {
	view, err := s.opts.Asks.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, askDTOOf(view))
}

func (s *Server) asksWire(ctx context.Context) (asksResponse, error) {
	listing, err := s.opts.Asks.List(ctx)
	if err != nil {
		return asksResponse{}, err
	}
	return asksResponse{AsOfSeq: listing.AsOf, Open: askDTOsOf(slices.Concat(listing.Open...)), PastDeadline: askDTOsOf(slices.Concat(listing.PastDeadline...)), Recent: askDTOsOf(listing.Recent)}, nil
}

func askDTOsOf(views []asks.View) []askDTO {
	out := []askDTO{}
	for _, view := range views {
		out = append(out, askDTOOf(view))
	}
	return out
}

func askDTOOf(view asks.View) askDTO {
	a := view.Ask
	origin := a.Origin()
	dto := askDTO{
		ID: a.ID().String(), Kind: string(a.Kind()), PersonaID: origin.Persona.String(), RunID: origin.Run.String(),
		TaskID: origin.Task.String(), GoalID: origin.Goal.String(), RoomID: origin.Room.String(), AskedIn: string(origin.In),
		Place: view.Place, Body: askBodyDTOOf(a.Body()), Why: a.Why(), Blocking: a.Blocking(), DecideBy: optionalStamp(a.DecideBy()),
		AskedAt: a.AskedAt().UTC().Format(time.RFC3339Nano), State: string(a.State()), GoesTo: string(view.GoesTo),
		Delivery: askDeliveryDTO{State: "none"},
	}
	if a.State() == domain.AskStateWithdrawn {
		dto.Withdrawn = a.Answer().Note
	}
	if a.State() == domain.AskStateAnswered || a.State() == domain.AskStateDismissed {
		answer := a.Answer()
		dto.Answer = &askAnswerDTO{Answers: askPickDTOsOf(answer.Picks), Verdict: string(answer.Verdict), Note: answer.Note, At: a.ClosedAt().UTC().Format(time.RFC3339Nano), By: a.AnsweredBy().String()}
		dto.Delivery.State = "pending"
	}
	if a.Delivered() {
		delivery := a.Delivery()
		dto.Delivery = askDeliveryDTO{State: "delivered", RunID: delivery.Run.String(), Route: string(delivery.Route), At: optionalStamp(delivery.At)}
	}
	if a.ForColleague() {
		handed := a.HandedTo()
		dto.Colleague = &askColleagueDTO{Role: a.To().String(), HandedTo: handed.Persona.String(), HandedAt: optionalStamp(handed.At), Waits: string(view.Waits), Busy: askBusyDTOsOf(view.Busy)}
	}
	return dto
}

func askBusyDTOsOf(busy []asks.Busy) []askBusyDTO {
	out := make([]askBusyDTO, len(busy))
	for i, b := range busy {
		out[i] = askBusyDTO{Name: b.Name, Doing: b.Doing, Project: b.Project}
	}
	return out
}
