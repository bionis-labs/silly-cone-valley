package domain

import (
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxPendingProposalsPerPersona = 100
	MaxPendingProposals           = 500
	MaxProposalReasonRunes        = 2000
)

type NotesMode string

const (
	NotesAtOnce   NotesMode = "at_once"
	NotesProposed NotesMode = "proposals"
	NotesOff      NotesMode = "off"
)

type ProposalID string

func ParseProposalID(s string) (ProposalID, error) {
	id, err := parseUUID("proposal_id", s)
	return ProposalID(id), err
}

func (id ProposalID) String() string { return string(id) }

type ProposalState string

const (
	ProposalPending  ProposalState = "pending"
	ProposalAccepted ProposalState = "accepted"
	ProposalRejected ProposalState = "rejected"
)

func ParseProposalState(s string) (ProposalState, error) {
	switch state := ProposalState(s); state {
	case ProposalPending, ProposalAccepted, ProposalRejected:
		return state, nil
	}
	return "", invalid("state", "must be pending, accepted or rejected")
}

type NoteProposal struct {
	id         ProposalID
	persona    PersonaID
	run        RunID
	note       Note
	proposedAt time.Time
	state      ProposalState
	decidedAt  time.Time
	record     RecordID
	reason     string
}

func ProposeNote(id ProposalID, persona PersonaID, run RunID, note Note, at time.Time) (NoteProposal, []Event, error) {
	if _, err := ParseProposalID(id.String()); err != nil {
		return NoteProposal{}, nil, err
	}
	if _, err := ParsePersonaID(persona.String()); err != nil {
		return NoteProposal{}, nil, err
	}
	if _, err := parseRecordTitle(note.Title()); err != nil {
		return NoteProposal{}, nil, err
	}
	if _, err := parseRecordBody(note.Text(), MaxRecordBodyBytes); err != nil {
		return NoteProposal{}, nil, err
	}
	proposal := NoteProposal{id: id, persona: persona, run: run, note: note, proposedAt: at, state: ProposalPending}
	return proposal, []Event{NoteProposed{ProposalID: id, PersonaID: persona, RunID: run, Title: note.Title(), Text: note.Text(), At: at}}, nil
}

func (p NoteProposal) ID() ProposalID { return p.id }

func (p NoteProposal) PersonaID() PersonaID { return p.persona }

func (p NoteProposal) RunID() RunID { return p.run }

func (p NoteProposal) Note() Note { return p.note }

func (p NoteProposal) ProposedAt() time.Time { return p.proposedAt }

func (p NoteProposal) State() ProposalState { return p.state }

func (p NoteProposal) Pending() bool { return p.state == ProposalPending }

func (p NoteProposal) DecidedAt() time.Time { return p.decidedAt }

func (p NoteProposal) Record() RecordID { return p.record }

func (p NoteProposal) Reason() string { return p.reason }

func (p NoteProposal) Accept(record RecordID, at time.Time) (NoteProposal, []Event, error) {
	switch p.state {
	case ProposalAccepted:
		return p, nil, nil
	case ProposalRejected:
		return p, nil, conflict("This note was rejected, so it cannot be accepted.")
	}
	if _, err := ParseRecordID(record.String()); err != nil {
		return p, nil, err
	}
	p.state, p.decidedAt, p.record = ProposalAccepted, at, record
	return p, []Event{NoteAccepted{ProposalID: p.id, PersonaID: p.persona, RecordID: record, At: at}}, nil
}

func (p NoteProposal) Reject(reason string, at time.Time) (NoteProposal, []Event, error) {
	reason, err := ParseProposalReason(reason)
	if err != nil {
		return p, nil, err
	}
	switch p.state {
	case ProposalRejected:
		return p, nil, nil
	case ProposalAccepted:
		return p, nil, conflict("This note was accepted, so it cannot be rejected.")
	}
	p.state, p.decidedAt, p.reason = ProposalRejected, at, reason
	return p, []Event{NoteRejected{ProposalID: p.id, PersonaID: p.persona, Reason: reason, At: at}}, nil
}

func ParseProposalReason(s string) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > MaxProposalReasonRunes || strings.ContainsFunc(s, unicode.IsControl) || !utf8.ValidString(s) {
		return "", invalid("reason", "must be one line of at most "+strconv.Itoa(MaxProposalReasonRunes)+" characters, with no tabs or other control characters")
	}
	return s, nil
}

func CheckProposalRoom(pendingOfPersona, pendingTotal int) error {
	switch {
	case pendingOfPersona >= MaxPendingProposalsPerPersona:
		return conflict("You already have " + strconv.Itoa(MaxPendingProposalsPerPersona) + " notes waiting for the owner. Carry on without a new note until they decide.")
	case pendingTotal >= MaxPendingProposals:
		return conflict("Too many notes are waiting for the owner. Carry on without a new note until they decide.")
	}
	return nil
}

type NoteProposalSnapshot struct {
	ID         ProposalID
	Persona    PersonaID
	Run        RunID
	Title      string
	Text       string
	ProposedAt time.Time
	State      ProposalState
	DecidedAt  time.Time
	Record     RecordID
	Reason     string
}

func (p NoteProposal) Snapshot() NoteProposalSnapshot {
	return NoteProposalSnapshot{ID: p.id, Persona: p.persona, Run: p.run, Title: p.note.Title(), Text: p.note.Text(), ProposedAt: p.proposedAt, State: p.state, DecidedAt: p.decidedAt, Record: p.record, Reason: p.reason}
}

func RestoreNoteProposal(s NoteProposalSnapshot) (NoteProposal, error) {
	if _, err := ParseProposalID(s.ID.String()); err != nil {
		return NoteProposal{}, err
	}
	if _, err := ParsePersonaID(s.Persona.String()); err != nil {
		return NoteProposal{}, err
	}
	state, err := ParseProposalState(string(s.State))
	if err != nil {
		return NoteProposal{}, err
	}
	note, err := ParseNote(s.Title, s.Text)
	if err != nil {
		return NoteProposal{}, err
	}
	if (state == ProposalAccepted) != (s.Record != "") || (state == ProposalPending) != s.DecidedAt.IsZero() {
		return NoteProposal{}, invalid("state", "does not match the record and the decision time")
	}
	return NoteProposal{id: s.ID, persona: s.Persona, run: s.Run, note: note, proposedAt: s.ProposedAt, state: state, decidedAt: s.DecidedAt, record: s.Record, reason: s.Reason}, nil
}

type NoteProposed struct {
	ProposalID ProposalID
	PersonaID  PersonaID
	RunID      RunID
	Title      string
	Text       string
	At         time.Time
}

func (NoteProposed) EventName() string { return "memory.proposed" }

func (e NoteProposed) OccurredAt() time.Time { return e.At }

type NoteAccepted struct {
	ProposalID ProposalID
	PersonaID  PersonaID
	RecordID   RecordID
	At         time.Time
}

func (NoteAccepted) EventName() string { return "memory.accepted" }

func (e NoteAccepted) OccurredAt() time.Time { return e.At }

type NoteRejected struct {
	ProposalID ProposalID
	PersonaID  PersonaID
	Reason     string
	At         time.Time
}

func (NoteRejected) EventName() string { return "memory.rejected" }

func (e NoteRejected) OccurredAt() time.Time { return e.At }
