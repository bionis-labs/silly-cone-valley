package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"
)

type ArgsDigest [sha256.Size]byte

func DigestOf(args []byte) ArgsDigest { return sha256.Sum256(args) }

func (d ArgsDigest) String() string { return hex.EncodeToString(d[:]) }

func ParseArgsDigest(s string) (ArgsDigest, error) {
	var digest ArgsDigest
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != len(digest) {
		return digest, invalid("args_digest", fmt.Sprintf("must be %d hex bytes", len(digest)))
	}
	copy(digest[:], raw)
	return digest, nil
}

type ConfirmationID string

func ParseConfirmationID(s string) (ConfirmationID, error) {
	id, err := parseUUID("confirmation_id", s)
	return ConfirmationID(id), err
}

func (id ConfirmationID) String() string { return string(id) }

type ConfirmationState string

const (
	ConfirmationOpen    ConfirmationState = "open"
	ConfirmationAllowed ConfirmationState = "allowed"
	ConfirmationDenied  ConfirmationState = "denied"
	ConfirmationClosed  ConfirmationState = "closed"
)

type ConfirmationDecision string

const (
	ConfirmationAllow ConfirmationDecision = "allow"
	ConfirmationDeny  ConfirmationDecision = "deny"
)

func ParseConfirmationDecision(s string) (ConfirmationDecision, error) {
	switch d := ConfirmationDecision(s); d {
	case ConfirmationAllow, ConfirmationDeny:
		return d, nil
	}
	return "", invalid("decision", "must be allow or deny")
}

type ConfirmationOutcome string

const (
	ConfirmationOK     ConfirmationOutcome = "ok"
	ConfirmationFailed ConfirmationOutcome = "failed"
	ConfirmationShut   ConfirmationOutcome = "closed"
)

const (
	ConfirmationStopped = "The engine stopped while this was running. It may have run; check before you ask again."
	ConfirmationDenial  = "You denied this request."
)

type ConfirmationRequest struct {
	Key      string
	Command  string
	Payload  string
	Digest   ArgsDigest
	Text     string
	Persona  PersonaID
	Approval ApprovalID
}

type Confirmation struct {
	ID          ConfirmationID
	Key         string
	Command     string
	Payload     string
	Digest      ArgsDigest
	Text        string
	Persona     PersonaID
	Approval    ApprovalID
	RequestedAt time.Time
	State       ConfirmationState
	DecidedAt   time.Time
	Outcome     ConfirmationOutcome
	Reason      string
	FinishedAt  time.Time
}

func groupedDigits(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + " " + s[i:]
	}
	return s
}

func CheckConfirmationText(text string) error {
	if n := utf8.RuneCountInString(text); n > MaxConfirmationRunes {
		return invalid("request", fmt.Sprintf("This request is too long to confirm here (%s characters; at most %s). Nothing was done.", groupedDigits(n), groupedDigits(MaxConfirmationRunes)))
	}
	return nil
}

func RequestConfirmation(id ConfirmationID, req ConfirmationRequest, at time.Time) (Confirmation, []Event, error) {
	if _, err := ParseConfirmationID(id.String()); err != nil {
		return Confirmation{}, nil, err
	}
	if !IsGuarded(req.Command) {
		return Confirmation{}, nil, invalid("command", req.Command+" is not a guarded command")
	}
	if req.Key == "" {
		return Confirmation{}, nil, invalid("key", "a confirmation needs the request's idempotency key")
	}
	if err := CheckConfirmationText(req.Text); err != nil {
		return Confirmation{}, nil, err
	}
	c := Confirmation{
		ID: id, Key: req.Key, Command: req.Command, Payload: req.Payload, Digest: req.Digest, Text: req.Text,
		Persona: req.Persona, Approval: req.Approval, RequestedAt: at, State: ConfirmationOpen,
	}
	return c, []Event{ConfirmationRequested{
		ConfirmationID: id, Command: c.Command, Payload: c.Payload, ArgsDigest: c.Digest, Text: c.Text, PersonaID: c.Persona, ApprovalID: c.Approval, At: at,
	}}, nil
}

func (c Confirmation) Same(command string, digest ArgsDigest) bool {
	return c.Command == command && c.Digest == digest
}

func (c Confirmation) Unfinished() bool { return c.State == ConfirmationAllowed && c.Outcome == "" }

func (c Confirmation) Refusal() error {
	switch {
	case c.State == ConfirmationOpen:
		return nil
	case c.State == ConfirmationDenied:
		return conflict(ConfirmationDenial)
	case c.Outcome == ConfirmationOK:
		return conflict("Already allowed, and it ran.")
	case c.Unfinished():
		return conflict("Already allowed. It is running.")
	}
	return conflict(c.Reason)
}

func (c Confirmation) Decide(decision ConfirmationDecision, at time.Time) (Confirmation, []Event, error) {
	switch {
	case c.State == ConfirmationOpen:
	case c.State == ConfirmationAllowed && decision == ConfirmationAllow, c.State == ConfirmationDenied && decision == ConfirmationDeny:
		return c, nil, nil
	default:
		return c, nil, c.Refusal()
	}
	c.State, c.DecidedAt = ConfirmationAllowed, at
	if decision == ConfirmationDeny {
		c.State = ConfirmationDenied
	}
	return c, []Event{ConfirmationDecided{ConfirmationID: c.ID, Decision: decision, At: at}}, nil
}

func (c Confirmation) Finish(outcome ConfirmationOutcome, reason string, at time.Time) (Confirmation, []Event, error) {
	switch {
	case outcome == ConfirmationShut && c.State == ConfirmationOpen:
		c.State = ConfirmationClosed
	case outcome != ConfirmationShut && c.Unfinished():
	default:
		return c, nil, nil
	}
	c.Outcome, c.Reason, c.FinishedAt = outcome, reason, at
	return c, []Event{ConfirmationFinished{ConfirmationID: c.ID, Outcome: outcome, Reason: reason, At: at}}, nil
}

type ConfirmationRequested struct {
	ConfirmationID ConfirmationID
	Command        string
	Payload        string
	ArgsDigest     ArgsDigest
	Text           string
	PersonaID      PersonaID
	ApprovalID     ApprovalID
	At             time.Time
}

type ConfirmationDecided struct {
	ConfirmationID ConfirmationID
	Decision       ConfirmationDecision
	At             time.Time
}

type ConfirmationFinished struct {
	ConfirmationID ConfirmationID
	Outcome        ConfirmationOutcome
	Reason         string
	At             time.Time
}

func (ConfirmationRequested) EventName() string { return "confirmation.requested" }
func (ConfirmationDecided) EventName() string   { return "confirmation.decided" }
func (ConfirmationFinished) EventName() string  { return "confirmation.finished" }

func (e ConfirmationRequested) OccurredAt() time.Time { return e.At }
func (e ConfirmationDecided) OccurredAt() time.Time   { return e.At }
func (e ConfirmationFinished) OccurredAt() time.Time  { return e.At }
