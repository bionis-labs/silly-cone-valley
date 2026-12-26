package run

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type StartInput struct {
	PersonaID   string
	Prompt      string
	Model       string
	Autocompact int
	Expect      *Basis
}

type Basis struct {
	Role         domain.Role
	Conversation domain.SessionID
}

func (b Basis) holds(p domain.Persona) bool {
	return b.Role == p.Role() && b.Conversation == p.Conversation()
}

type LiveRun struct {
	RunView
	Chat          bool
	TakesMessages bool
	Background    []domain.BackgroundWork
}

type ApprovalView struct {
	ID        string
	ToolUseID string
	Tool      string
	Tier      string
	Reason    string
	Input     string
	Hash      string
	Rules     []string
	Keeps     []string
	OpenedAt  time.Time
	ExpiresAt time.Time
}

type RunView struct {
	ID          string
	PersonaID   string
	State       string
	Waiting     bool
	TurnRunning bool
	Turns       int
	Model       string
	Workspace   string
	Confined    bool
	EndedAs     string
	StartedAt   time.Time
	EndedAt     time.Time
	Session     string
	Resumes     bool
	Detached    bool
	Approvals   []ApprovalView
}

type DeskView struct {
	AsOf       uint64
	Runs       []RunView
	LanePaused bool
	Lane       LaneView
	Chip       bool
	MaxLive    int
}

type InterruptView struct {
	Cancelled bool
	Escalated bool
}

func viewOf(r domain.Run) RunView {
	view := RunView{
		ID: r.ID().String(), PersonaID: r.PersonaID().String(), State: string(r.State()), Waiting: r.Waiting(), TurnRunning: r.TurnRunning(),
		Turns: r.Turns(), Model: r.Model().String(), Workspace: r.Workspace().String(), Confined: r.Confined(), EndedAs: string(r.EndedAs()), StartedAt: r.StartedAt(), EndedAt: r.EndedAt(), Session: r.Session().String(), Resumes: r.ResumesSession(), Detached: r.Detached(),
	}
	for _, a := range r.OpenApprovals() {
		view.Approvals = append(view.Approvals, ApprovalView{
			ID: a.ID().String(), ToolUseID: a.ToolUseID(), Tool: a.Tool(), Tier: a.Tier().String(), Reason: a.Cause().String(), Input: string(a.Input()),
			Hash: a.Hash(), Rules: a.Rules(), Keeps: keepNames(a.Keeps()), OpenedAt: a.OpenedAt(), ExpiresAt: a.ExpiresAt(),
		})
	}
	return view
}

type PendingApproval struct {
	PersonaID string
	Approval  ApprovalView
}

type HistoryView struct {
	Runs []RunView
	Next uint64
}

func keepNames(keeps []domain.ApprovalKeep) []string {
	names := make([]string, 0, len(keeps))
	for _, k := range keeps {
		names = append(names, string(k))
	}
	return names
}
