package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/proposals"
)

type proposalIDPayload struct {
	ProposalID string `json:"proposal_id"`
}

type proposalRejectPayload struct {
	ProposalID string `json:"proposal_id"`
	Reason     string `json:"reason"`
}

type proposalDTO struct {
	ID         string     `json:"id"`
	PersonaID  string     `json:"persona_id"`
	RunID      string     `json:"run_id"`
	Title      string     `json:"title"`
	Text       string     `json:"text"`
	State      string     `json:"state"`
	ProposedAt time.Time  `json:"proposed_at"`
	DecidedAt  *time.Time `json:"decided_at"`
	RecordID   string     `json:"record_id"`
	Reason     string     `json:"reason"`
	Replayed   bool       `json:"replayed,omitempty"`
}

type proposalsSnapshotDTO struct {
	AsOfSeq   uint64        `json:"as_of_seq"`
	Proposals []proposalDTO `json:"proposals"`
	Limits    struct {
		PerPersona int `json:"per_persona"`
		Total      int `json:"total"`
	} `json:"limits"`
}

var proposalCommands = map[string]commandSpec{
	"memory.accept": spec(`{"proposal_id": "..."}`, bound((*Server).acceptProposal)),
	"memory.reject": spec(`{"proposal_id": "...", "reason": "optional, one line"}`, bound((*Server).rejectProposal)),
}

func (s *Server) acceptProposal(ctx context.Context, p proposalIDPayload) (any, error) {
	view, err := s.opts.Proposals.AcceptProposal(ctx, p.ProposalID)
	if err != nil {
		return nil, err
	}
	return proposalOf(view), nil
}

func (s *Server) rejectProposal(ctx context.Context, p proposalRejectPayload) (any, error) {
	view, err := s.opts.Proposals.RejectProposal(ctx, p.ProposalID, p.Reason)
	if err != nil {
		return nil, err
	}
	return proposalOf(view), nil
}

func (s *Server) proposalsSnapshot(w http.ResponseWriter, r *http.Request) {
	listing, err := s.opts.Proposals.ListProposals(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dto := proposalsSnapshotDTO{AsOfSeq: listing.AsOf, Proposals: make([]proposalDTO, 0, len(listing.Views))}
	dto.Limits.PerPersona, dto.Limits.Total = domain.MaxPendingProposalsPerPersona, domain.MaxPendingProposals
	for _, view := range listing.Views {
		dto.Proposals = append(dto.Proposals, proposalOf(view))
	}
	writeJSON(w, http.StatusOK, dto)
}

func proposalOf(view proposals.View) proposalDTO {
	dto := proposalDTO{
		ID: view.ID, PersonaID: view.Persona, RunID: view.Run, Title: view.Title, Text: view.Text, State: view.State,
		ProposedAt: view.Proposed.UTC(), RecordID: view.Record, Reason: view.Reason, Replayed: view.Replayed,
	}
	if !view.Decided.IsZero() {
		at := view.Decided.UTC()
		dto.DecidedAt = &at
	}
	return dto
}
