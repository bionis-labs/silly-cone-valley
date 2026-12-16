package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type noteProposedPayload struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	RunID      string `json:"run_id"`
	Title      string `json:"title"`
	Text       string `json:"text"`
}

type noteAcceptedPayload struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	RecordID   string `json:"record_id"`
}

type noteRejectedPayload struct {
	ProposalID string `json:"proposal_id"`
	PersonaID  string `json:"persona_id"`
	Reason     string `json:"reason"`
}

func encodeProposalEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.NoteProposed:
		return noteProposedPayload{e.ProposalID.String(), e.PersonaID.String(), e.RunID.String(), e.Title, e.Text}, true
	case domain.NoteAccepted:
		return noteAcceptedPayload{e.ProposalID.String(), e.PersonaID.String(), e.RecordID.String()}, true
	case domain.NoteRejected:
		return noteRejectedPayload{e.ProposalID.String(), e.PersonaID.String(), e.Reason}, true
	}
	return nil, false
}

var proposalDecoders = map[string]decoder{
	"memory.proposed": decodeNoteProposed,
	"memory.accepted": decodeNoteAccepted,
	"memory.rejected": decodeNoteRejected,
}

func decodeProposalEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := proposalDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

func decodeNoteProposed(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[noteProposedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, persona, err := proposalParts(p.ProposalID, p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.NoteProposed{ProposalID: id, PersonaID: persona, RunID: domain.RunID(p.RunID), Title: p.Title, Text: p.Text, At: at}, nil
}

func decodeNoteAccepted(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[noteAcceptedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, persona, err := proposalParts(p.ProposalID, p.PersonaID)
	if err != nil {
		return nil, err
	}
	record, err := domain.ParseRecordID(p.RecordID)
	if err != nil {
		return nil, err
	}
	return domain.NoteAccepted{ProposalID: id, PersonaID: persona, RecordID: record, At: at}, nil
}

func decodeNoteRejected(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[noteRejectedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, persona, err := proposalParts(p.ProposalID, p.PersonaID)
	if err != nil {
		return nil, err
	}
	return domain.NoteRejected{ProposalID: id, PersonaID: persona, Reason: p.Reason, At: at}, nil
}

func proposalParts(proposal, persona string) (domain.ProposalID, domain.PersonaID, error) {
	id, err := domain.ParseProposalID(proposal)
	if err != nil {
		return "", "", err
	}
	personaID, err := domain.ParsePersonaID(persona)
	return id, personaID, err
}
