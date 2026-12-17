package domain

import (
	"bytes"
	"slices"
	"time"
)

type ApprovalSnapshot struct {
	ID        ApprovalID
	ToolUseID string
	Tool      string
	Input     []byte
	Hash      string
	Tier      Tier
	Cause     ApprovalCause
	Rules     []string
	Keeps     []ApprovalKeep
	State     ApprovalState
	Decision  ApprovalDecision
	Keep      ApprovalKeep
	Note      string
	Reason    CloseReason
	OpenedAt  time.Time
	ExpiresAt time.Time
	ClosedAt  time.Time
}

type RunSnapshot struct {
	ID          RunID
	PersonaID   PersonaID
	Workspace   Workspace
	Model       Model
	Window      int
	Confined    bool
	Session     SessionID
	Resumes     bool
	Detached    bool
	State       RunState
	TurnRunning bool
	Turns       int
	EndedAs     Outcome
	StartedAt   time.Time
	EndedAt     time.Time
	Approvals   []ApprovalSnapshot
}

func (r Run) Snapshot() RunSnapshot {
	s := RunSnapshot{
		ID: r.id, PersonaID: r.persona, Workspace: r.workspace, Model: r.model, Window: r.window, Confined: r.confined, Session: r.session, Resumes: r.resumes, Detached: r.detached,
		State: r.state, TurnRunning: r.turnRunning, Turns: r.turns, EndedAs: r.endedAs, StartedAt: r.startedAt, EndedAt: r.endedAt,
	}
	for _, a := range r.approvals {
		s.Approvals = append(s.Approvals, ApprovalSnapshot{
			ID: a.id, ToolUseID: a.toolUseID, Tool: a.tool, Input: bytes.Clone(a.input), Hash: a.hash, Tier: a.tier, Cause: a.cause,
			Rules: slices.Clone(a.rules), Keeps: slices.Clone(a.keeps), State: a.state, Decision: a.decision, Keep: a.keep, Note: a.note, Reason: a.reason, OpenedAt: a.openedAt, ExpiresAt: a.expiresAt, ClosedAt: a.closedAt,
		})
	}
	return s
}

var runStates = []RunState{RunStateStarting, RunStateLive, RunStateHibernated, RunStateInterrupted, RunStateResuming, RunStateEnded}

func RestoreRun(s RunSnapshot) (Run, error) {
	if s.Window < 0 {
		return Run{}, invalid("window", "must not be negative")
	}
	if !slices.Contains(runStates, s.State) {
		return Run{}, invalid("state", "is not a run state")
	}
	if (s.State == RunStateEnded) != (s.EndedAs != "") {
		return Run{}, invalid("ended_as", "must be set exactly when the run has ended")
	}
	r := Run{
		id: s.ID, persona: s.PersonaID, workspace: s.Workspace, model: s.Model, window: s.Window, confined: s.Confined, session: s.Session, resumes: s.Resumes, detached: s.Detached,
		state: s.State, turnRunning: s.TurnRunning, turns: s.Turns, endedAs: s.EndedAs, startedAt: s.StartedAt, endedAt: s.EndedAt,
	}
	for _, a := range s.Approvals {
		restored, err := restoreApproval(a)
		if err != nil {
			return Run{}, err
		}
		if restored.IsOpen() && s.State != RunStateLive {
			return Run{}, invalid("approvals", "an open approval needs a live run")
		}
		r.approvals = append(r.approvals, restored)
	}
	return r, nil
}

func restoreApproval(s ApprovalSnapshot) (Approval, error) {
	switch {
	case s.State != ApprovalStateOpen && s.State != ApprovalStateDecided && s.State != ApprovalStateExpired:
		return Approval{}, invalid("approval_state", "is not open, decided or expired")
	case !s.Tier.asksTheOwner():
		return Approval{}, invalid("tier", "does not ask the owner")
	case (s.State == ApprovalStateOpen) != (len(s.Input) > 0):
		return Approval{}, invalid("input", "is kept exactly while the approval is open")
	case s.State == ApprovalStateDecided && s.Decision == "":
		return Approval{}, invalid("decision", "is missing")
	case s.State == ApprovalStateExpired && s.Reason == "":
		return Approval{}, invalid("reason", "is missing")
	}
	cause, err := ParseApprovalCause(string(s.Cause))
	if err != nil {
		return Approval{}, err
	}
	keep, err := ParseApprovalKeep(string(s.Keep))
	if err != nil {
		return Approval{}, err
	}
	return Approval{
		id: s.ID, toolUseID: s.ToolUseID, tool: s.Tool, input: bytes.Clone(s.Input), hash: s.Hash, tier: s.Tier, cause: cause,
		rules: slices.Clone(s.Rules), keeps: slices.Clone(s.Keeps), state: s.State, decision: s.Decision, keep: keep, note: s.Note, reason: s.Reason, openedAt: s.OpenedAt, expiresAt: s.ExpiresAt, closedAt: s.ClosedAt,
	}, nil
}
