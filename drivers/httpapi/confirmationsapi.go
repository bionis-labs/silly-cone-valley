package httpapi

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type confirmationDTO struct {
	ID          string `json:"id"`
	Command     string `json:"command"`
	Text        string `json:"text"`
	PersonaID   string `json:"persona_id"`
	ApprovalID  string `json:"approval_id"`
	RequestedAt string `json:"requested_at"`
	State       string `json:"state"`
	DecidedAt   string `json:"decided_at"`
	Outcome     string `json:"outcome"`
	Reason      string `json:"reason"`
	FinishedAt  string `json:"finished_at"`
	GoalID      string `json:"goal_id,omitempty"`
	TaskID      string `json:"task_id,omitempty"`
}

type confirmationRequiredDTO struct {
	Accepted     bool            `json:"accepted"`
	Code         string          `json:"code"`
	Confirmation confirmationDTO `json:"confirmation"`
}

type confirmationsDTO struct {
	AsOfSeq uint64            `json:"as_of_seq"`
	Open    []confirmationDTO `json:"open"`
	Recent  []confirmationDTO `json:"recent"`
}

type decideConfirmationPayload struct {
	ConfirmationID string `json:"confirmation_id"`
	Decision       string `json:"decision"`
}

var confirmationCommands = map[string]commandSpec{
	"confirmation.decide": spec(`{"confirmation_id": "...", "decision": "allow|deny"}`, bound((*Server).decideConfirmation)),
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func confirmationTarget(c domain.Confirmation) (goalID, taskID string) {
	req := commandRequest{Type: c.Command, Payload: jsontext.Value(c.Payload)}
	switch c.Command {
	case "goal.ship":
		if p, err := payloadOf[shipPayload](req); err == nil {
			return p.GoalID, ""
		}
	case "task.approve":
		if p, err := payloadOf[approvePayloadTask](req); err == nil {
			return "", p.TaskID
		}
	}
	return "", ""
}

func toConfirmationDTO(c domain.Confirmation) confirmationDTO {
	goalID, taskID := confirmationTarget(c)
	return confirmationDTO{
		ID: c.ID.String(), Command: c.Command, Text: c.Text, PersonaID: c.Persona.String(), ApprovalID: string(c.Approval), RequestedAt: stamp(c.RequestedAt),
		State: string(c.State), DecidedAt: stamp(c.DecidedAt), Outcome: string(c.Outcome), Reason: c.Reason, FinishedAt: stamp(c.FinishedAt),
		GoalID: goalID, TaskID: taskID,
	}
}

func (s *Server) park(w http.ResponseWriter, r *http.Request, req commandRequest, do command, need *guarded) {
	c, err := s.opts.Confirmations.Park(r.Context(), domain.ConfirmationRequest{
		Key: req.key, Command: req.Type, Payload: string(do.canonical), Digest: do.digest, Text: need.text, Persona: need.persona, Approval: need.approval,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeParked(w, c)
}

func writeParked(w http.ResponseWriter, c domain.Confirmation) {
	writeJSON(w, http.StatusAccepted, confirmationRequiredDTO{Code: "confirmation_required", Confirmation: toConfirmationDTO(c)})
}

func (s *Server) runConfirmed(ctx context.Context, c domain.Confirmation) ([]byte, error) {
	do, err := s.commandFor(commandRequest{Type: c.Command, Payload: jsontext.Value(c.Payload)})
	if err != nil {
		return nil, err
	}
	if do.digest != c.Digest {
		return nil, fmt.Errorf("httpapi: the stored request %s no longer reads as it was asked", c.ID)
	}
	body, _, err := s.opts.Guard.Once(ctx, c.Key, do.digest, do.run)
	return body, err
}

func (s *Server) decideConfirmation(ctx context.Context, p decideConfirmationPayload) (any, error) {
	body, c, err := s.opts.Confirmations.Decide(ctx, p.ConfirmationID, p.Decision, s.runStored)
	if err != nil {
		return nil, err
	}
	if body == nil {
		return toConfirmationDTO(c), nil
	}
	var ran struct {
		Result jsontext.Value `json:"result"`
	}
	if err := json.Unmarshal(body, &ran); err != nil {
		return nil, fmt.Errorf("httpapi: read the result of %s: %w", c.Command, err)
	}
	return ran.Result, nil
}

func writeCommandBody(w http.ResponseWriter, body []byte, replayed bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Idempotent-Replayed", fmt.Sprint(replayed))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) confirmationsSnapshot(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Confirmations.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := confirmationsDTO{AsOfSeq: list.AsOf, Open: []confirmationDTO{}, Recent: []confirmationDTO{}}
	for _, c := range list.Open {
		out.Open = append(out.Open, toConfirmationDTO(c))
	}
	for _, c := range list.Recent {
		out.Recent = append(out.Recent, toConfirmationDTO(c))
	}
	writeJSON(w, http.StatusOK, out)
}

type confirmationRequestedData struct {
	ConfirmationID string `json:"confirmation_id"`
	Command        string `json:"command"`
	PersonaID      string `json:"persona_id"`
	ApprovalID     string `json:"approval_id"`
}

type confirmationDecidedData struct {
	ConfirmationID string `json:"confirmation_id"`
	Decision       string `json:"decision"`
}

type confirmationFinishedData struct {
	ConfirmationID string `json:"confirmation_id"`
	Outcome        string `json:"outcome"`
	Reason         string `json:"reason"`
}

func confirmationEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ConfirmationRequested:
		return confirmationRequestedData{ConfirmationID: e.ConfirmationID.String(), Command: e.Command, PersonaID: e.PersonaID.String(), ApprovalID: string(e.ApprovalID)}, true
	case domain.ConfirmationDecided:
		return confirmationDecidedData{ConfirmationID: e.ConfirmationID.String(), Decision: string(e.Decision)}, true
	case domain.ConfirmationFinished:
		return confirmationFinishedData{ConfirmationID: e.ConfirmationID.String(), Outcome: string(e.Outcome), Reason: e.Reason}, true
	}
	return nil, false
}
