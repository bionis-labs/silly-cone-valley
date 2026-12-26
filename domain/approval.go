package domain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"
)

const (
	ApprovalLifetime = 24 * time.Hour
	maxNoteLength    = 10000
	maxEventInput    = 2048
	maxEventPreview  = 2048
)

type ApprovalID string

func ParseApprovalID(s string) (ApprovalID, error) {
	id, err := parseUUID("approval_id", s)
	return ApprovalID(id), err
}

func (id ApprovalID) String() string { return string(id) }

func parseUUID(field, s string) (string, error) {
	parsed, err := uuid.Parse(s)
	if err != nil {
		return "", invalid(field, "is not a uuid")
	}
	return parsed.String(), nil
}

type Tier string

const (
	TierT0 Tier = "T0"
	TierT2 Tier = "T2"
	TierT4 Tier = "T4"
)

func ParseTier(s string) (Tier, error) {
	switch t := Tier(s); t {
	case TierT0, TierT2, TierT4:
		return t, nil
	}
	return "", invalid("tier", "is not T0, T2 or T4")
}

func (t Tier) String() string { return string(t) }

func (t Tier) asksTheOwner() bool { return t == TierT2 }

type ApprovalState string

const (
	ApprovalStateOpen    ApprovalState = "open"
	ApprovalStateDecided ApprovalState = "decided"
	ApprovalStateExpired ApprovalState = "expired"
)

type ApprovalDecision string

const (
	ApprovalAllowed ApprovalDecision = "allow"
	ApprovalDenied  ApprovalDecision = "deny"
)

func ParseApprovalDecision(s string) (ApprovalDecision, error) {
	switch d := ApprovalDecision(s); d {
	case ApprovalAllowed, ApprovalDenied:
		return d, nil
	}
	return "", invalid("decision", "is not allow or deny")
}

type CloseReason string

const (
	CloseExpired       CloseReason = "expired"
	CloseTurnEnded     CloseReason = "turn_ended"
	CloseProcessExited CloseReason = "process_exited"
	CloseStopped       CloseReason = "stopped"
	CloseDrained       CloseReason = "drained"
	CloseEngineRestart CloseReason = "engine_restart"
)

type ApprovalRequest struct {
	ID        ApprovalID
	ToolUseID string
	Tool      string
	Input     []byte
	Tier      Tier
	Cause     ApprovalCause
	Rules     []string
	Keeps     []ApprovalKeep
}

type Approval struct {
	id        ApprovalID
	toolUseID string
	tool      string
	input     []byte
	hash      string
	tier      Tier
	cause     ApprovalCause
	rules     []string
	keeps     []ApprovalKeep
	state     ApprovalState
	decision  ApprovalDecision
	keep      ApprovalKeep
	note      string
	reason    CloseReason
	openedAt  time.Time
	expiresAt time.Time
	closedAt  time.Time
}

func openApproval(req ApprovalRequest, at time.Time) (Approval, error) {
	switch {
	case req.ToolUseID == "":
		return Approval{}, invalid("tool_use_id", "is empty")
	case req.Tool == "":
		return Approval{}, invalid("tool", "is empty")
	case !req.Tier.asksTheOwner():
		return Approval{}, invalid("tier", "does not ask the owner")
	case !slices.Contains(approvalCauses, req.Cause):
		return Approval{}, invalid("cause", "is not a kind of request the engine knows")
	}
	rules, keeps := keepsOffered(req)
	return Approval{
		id: req.ID, toolUseID: req.ToolUseID, tool: req.Tool, input: bytes.Clone(req.Input), hash: hashOf(req.Input),
		tier: req.Tier, cause: req.Cause, rules: rules, keeps: keeps, state: ApprovalStateOpen, openedAt: at, expiresAt: at.Add(ApprovalLifetime),
	}, nil
}

func (a Approval) ID() ApprovalID { return a.id }

func (a Approval) ToolUseID() string { return a.toolUseID }

func (a Approval) Tool() string { return a.tool }

func (a Approval) Input() []byte { return bytes.Clone(a.input) }

func (a Approval) Hash() string { return a.hash }

func (a Approval) Tier() Tier { return a.tier }

func (a Approval) Cause() ApprovalCause { return a.cause }

func (a Approval) State() ApprovalState { return a.state }

func (a Approval) Decision() ApprovalDecision { return a.decision }

func (a Approval) Rules() []string { return slices.Clone(a.rules) }

func (a Approval) Keeps() []ApprovalKeep { return slices.Clone(a.keeps) }

func (a Approval) Keep() ApprovalKeep { return a.keep }

func (a Approval) Note() string { return a.note }

func (a Approval) Reason() CloseReason { return a.reason }

func (a Approval) OpenedAt() time.Time { return a.openedAt }

func (a Approval) ExpiresAt() time.Time { return a.expiresAt }

func (a Approval) ClosedAt() time.Time { return a.closedAt }

func (a Approval) IsOpen() bool { return a.state == ApprovalStateOpen }

func (a Approval) decide(d ApprovalDecision, note string, at time.Time) (Approval, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNoteLength {
		return Approval{}, invalid("note", "is too long")
	}
	closed := a.closed(at)
	closed.state, closed.decision, closed.note = ApprovalStateDecided, d, note
	return closed, nil
}

func (a Approval) expire(reason CloseReason, at time.Time) Approval {
	closed := a.closed(at)
	closed.state, closed.reason = ApprovalStateExpired, reason
	return closed
}

func (a Approval) closed(at time.Time) Approval {
	a.input, a.closedAt = nil, at
	return a
}

func hashOf(input []byte) string {
	sum := sha256.Sum256(input)
	return hex.EncodeToString(sum[:])
}

func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + "…"
}
