package httpapi

import "github.com/bionis-labs/silly-cone-valley/domain"

type noteProposedData struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	RunID      string `json:"run_id"`
	Title      string `json:"title"`
}

type noteAcceptedData struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	RecordID   string `json:"record_id"`
}

type noteRejectedData struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	Reason     string `json:"reason"`
}

func proposalEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.NoteProposed:
		return noteProposedData{ProposalID: e.ProposalID.String(), PersonaID: e.PersonaID.String(), RunID: e.RunID.String(), Title: e.Title}, true
	case domain.NoteAccepted:
		return noteAcceptedData{ProposalID: e.ProposalID.String(), PersonaID: e.PersonaID.String(), RecordID: e.RecordID.String()}, true
	case domain.NoteRejected:
		return noteRejectedData{ProposalID: e.ProposalID.String(), PersonaID: e.PersonaID.String(), Reason: e.Reason}, true
	}
	return nil, false
}
