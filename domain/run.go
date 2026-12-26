package domain

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const maxModelLength = 64

type RunID string

func ParseRunID(s string) (RunID, error) {
	id, err := parseUUID("run_id", s)
	return RunID(id), err
}

func (id RunID) String() string { return string(id) }

type SessionID string

func ParseSessionID(s string) (SessionID, error) {
	id, err := parseUUID("session_id", s)
	return SessionID(id), err
}

func (id SessionID) String() string { return string(id) }

type Workspace struct{ path string }

func ParseWorkspace(s string) (Workspace, error) {
	if !filepath.IsAbs(s) || filepath.Clean(s) != s {
		return Workspace{}, invalid("workspace", "must be a clean absolute path")
	}
	return Workspace{path: s}, nil
}

func (w Workspace) String() string { return w.path }

type Model struct{ value string }

func ParseModel(s string) (Model, error) {
	if s == "" || len(s) > maxModelLength || strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return Model{}, invalid("model", "must be 1 to 64 characters without spaces or control characters")
	}
	return Model{value: s}, nil
}

func (m Model) String() string { return m.value }

const maxPromptRunes = 200000

type Prompt struct{ text string }

func ParsePrompt(s string) (Prompt, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return Prompt{}, invalid("prompt", "is empty")
	}
	if utf8.RuneCountInString(s) > maxPromptRunes {
		return Prompt{}, invalid("prompt", "is too long")
	}
	if strings.ContainsRune(s, 0) {
		return Prompt{}, invalid("prompt", "contains a NUL character")
	}
	return Prompt{text: s}, nil
}

func (p Prompt) String() string { return p.text }

type RunState string

const (
	RunStateStarting    RunState = "starting"
	RunStateLive        RunState = "live"
	RunStateHibernated  RunState = "hibernated"
	RunStateInterrupted RunState = "interrupted"
	RunStateResuming    RunState = "resuming"
	RunStateEnded       RunState = "ended"
)

type Outcome string

const (
	OutcomeStopped     Outcome = "stopped"
	OutcomeStartFailed Outcome = "start_failed"
	OutcomeAuthFailed  Outcome = "auth_failed"
	OutcomeReplaced    Outcome = "replaced"
)

type InterruptReason string

const (
	InterruptEngineRestart InterruptReason = "engine_restart"
	InterruptProcessExit   InterruptReason = "process_exit"
	InterruptEscalated     InterruptReason = "escalated"
	InterruptResumeFailed  InterruptReason = "resume_failed"
)

var interruptSources = map[InterruptReason][]RunState{
	InterruptEngineRestart: {RunStateStarting, RunStateLive, RunStateResuming},
	InterruptProcessExit:   {RunStateLive},
	InterruptEscalated:     {RunStateLive},
	InterruptResumeFailed:  {RunStateResuming},
}

var interruptCloses = map[InterruptReason]CloseReason{
	InterruptEngineRestart: CloseEngineRestart,
	InterruptProcessExit:   CloseProcessExited,
	InterruptEscalated:     CloseProcessExited,
	InterruptResumeFailed:  CloseProcessExited,
}

type RuntimeInit struct {
	CLIVersion     string
	Tools          []string
	PermissionMode string
	Note           string
}

type TokenUsage struct {
	Input      int
	Output     int
	CacheRead  int
	CacheWrite int
	CostUSD    float64
}

type TurnResult struct {
	IsError        bool
	TerminalReason string
	Usage          TokenUsage
	Context        int
}

type ProcessExit struct {
	Code  int
	Swept int
}

type Run struct {
	id          RunID
	persona     PersonaID
	workspace   Workspace
	model       Model
	window      int
	confined    bool
	session     SessionID
	resumes     bool
	detached    bool
	state       RunState
	turnRunning bool
	turns       int
	endedAs     Outcome
	startedAt   time.Time
	endedAt     time.Time
	approvals   []Approval
}

func StartRunInSession(id RunID, persona PersonaID, workspace Workspace, model Model, window int, confined bool, session SessionID, resumes bool, at time.Time) (Run, []Event) {
	return startRunInSession(id, persona, workspace, model, window, confined, session, resumes, false, at)
}

func StartDetachedRunInSession(id RunID, persona PersonaID, workspace Workspace, model Model, window int, confined bool, session SessionID, at time.Time) (Run, []Event) {
	return startRunInSession(id, persona, workspace, model, window, confined, session, false, true, at)
}

func startRunInSession(id RunID, persona PersonaID, workspace Workspace, model Model, window int, confined bool, session SessionID, resumes, detached bool, at time.Time) (Run, []Event) {
	r := Run{id: id, persona: persona, workspace: workspace, model: model, window: window, confined: confined, session: session, resumes: resumes, detached: detached, state: RunStateStarting, startedAt: at}
	return r, []Event{RunStarted{RunID: id, PersonaID: persona, Workspace: workspace.String(), Model: model.String(), Window: window, Confined: confined, Session: session.String(), ResumesSession: resumes, Detached: detached, At: at}}
}

func (r Run) ID() RunID { return r.id }

func (r Run) PersonaID() PersonaID { return r.persona }

func (r Run) Workspace() Workspace { return r.workspace }

func (r Run) Model() Model { return r.model }

func (r Run) Window() int { return r.window }

func (r Run) Confined() bool { return r.confined }

func (r Run) Session() SessionID { return cmp.Or(r.session, SessionID(r.id)) }

func (r Run) ResumesSession() bool { return r.resumes }

func (r Run) Detached() bool { return r.detached }

func (r Run) OpensSession() bool { return !r.resumes }

func (r Run) OpensConversation() bool { return !r.resumes && !r.detached }

func (r Run) State() RunState { return r.state }

func (r Run) TurnRunning() bool { return r.turnRunning }

func (r Run) Turns() int { return r.turns }

func (r Run) EndedAs() Outcome { return r.endedAs }

func (r Run) StartedAt() time.Time { return r.startedAt }

func (r Run) EndedAt() time.Time { return r.endedAt }

func (r Run) Approvals() []Approval { return slices.Clone(r.approvals) }

func (r Run) OpenApprovals() []Approval {
	return slices.DeleteFunc(slices.Clone(r.approvals), func(a Approval) bool { return !a.IsOpen() })
}

func (r Run) Waiting() bool { return len(r.OpenApprovals()) > 0 }

func (r Run) require(action string, allowed ...RunState) error {
	if slices.Contains(allowed, r.state) {
		return nil
	}
	return conflict("a " + string(r.state) + " run cannot " + action)
}

func (r Run) InitValidated(init RuntimeInit, at time.Time) (Run, []Event, error) {
	if err := r.require("validate its init", RunStateStarting, RunStateResuming); err != nil {
		return r, nil, err
	}
	event := Event(RunInitValidated{RunID: r.id, CLIVersion: init.CLIVersion, Tools: slices.Clone(init.Tools), PermissionMode: init.PermissionMode, Note: init.Note, At: at})
	if r.state == RunStateResuming {
		event = RunResumed{RunID: r.id, CLIVersion: init.CLIVersion, Note: init.Note, At: at}
	}
	r.state, r.turnRunning = RunStateLive, true
	return r, []Event{event}, nil
}

func (r Run) StartFailed(exit ProcessExit, at time.Time) (Run, []Event, error) {
	if err := r.require("fail to start", RunStateStarting); err != nil {
		return r, nil, err
	}
	return r.end(OutcomeStartFailed, CloseProcessExited, exit, at)
}

func (r Run) AuthFailed(exit ProcessExit, at time.Time) (Run, []Event, error) {
	if err := r.require("fail to log in", RunStateStarting, RunStateLive, RunStateResuming); err != nil {
		return r, nil, err
	}
	return r.end(OutcomeAuthFailed, CloseProcessExited, exit, at)
}

func (r Run) Stop(exit ProcessExit, at time.Time) (Run, []Event, error) {
	if err := r.require("be stopped", RunStateStarting, RunStateLive, RunStateHibernated, RunStateInterrupted, RunStateResuming); err != nil {
		return r, nil, err
	}
	return r.end(OutcomeStopped, CloseStopped, exit, at)
}

func (r Run) Replace(at time.Time) (Run, []Event, error) {
	if err := r.require("be replaced by a newer run", RunStateHibernated, RunStateInterrupted); err != nil {
		return r, nil, err
	}
	return r.end(OutcomeReplaced, CloseStopped, ProcessExit{}, at)
}

func (r Run) end(outcome Outcome, reason CloseReason, exit ProcessExit, at time.Time) (Run, []Event, error) {
	r, events := r.closeApprovals(reason, at)
	r.state, r.turnRunning, r.endedAs, r.endedAt = RunStateEnded, false, outcome, at
	return r, append(events, RunEnded{RunID: r.id, Outcome: outcome, ExitCode: exit.Code, Swept: exit.Swept, At: at}), nil
}

func (r Run) Interrupted(reason InterruptReason, at time.Time) (Run, []Event, error) {
	if err := r.require("be interrupted by "+string(reason), interruptSources[reason]...); err != nil {
		return r, nil, err
	}
	r, events := r.closeApprovals(interruptCloses[reason], at)
	r.state, r.turnRunning = RunStateInterrupted, false
	return r, append(events, RunInterrupted{RunID: r.id, Reason: reason, At: at}), nil
}

func (r Run) Drain(at time.Time) (Run, []Event, error) {
	if err := r.require("drain", RunStateLive); err != nil {
		return r, nil, err
	}
	r, events := r.closeApprovals(CloseDrained, at)
	r.state, r.turnRunning = RunStateHibernated, false
	return r, append(events, RunHibernated{RunID: r.id, At: at}), nil
}

func (r Run) Resume() (Run, []Event, error) {
	if err := r.require("resume", RunStateHibernated, RunStateInterrupted); err != nil {
		return r, nil, err
	}
	r.state = RunStateResuming
	return r, nil, nil
}

func (r Run) OwnerSaid(prompt Prompt, at time.Time) (Run, []Event, error) {
	if err := r.require("take a message", RunStateStarting, RunStateLive); err != nil {
		return r, nil, err
	}
	return r, []Event{r.Said(RoleOwner, prompt.String(), at)}, nil
}

func (r Run) TurnStarted() (Run, []Event, error) {
	if err := r.require("start a turn", RunStateLive); err != nil {
		return r, nil, err
	}
	r.turnRunning = true
	return r, nil, nil
}

func (r Run) TurnCompleted(result TurnResult, at time.Time) (Run, []Event, error) {
	if err := r.require("complete a turn", RunStateLive); err != nil {
		return r, nil, err
	}
	r, events := r.closeApprovals(CloseTurnEnded, at)
	r.turnRunning = false
	r.turns++
	completed := RunTurnCompleted{RunID: r.id, IsError: result.IsError, TerminalReason: result.TerminalReason, Turns: r.turns, Usage: result.Usage, Context: result.Context, At: at}
	return r, append(events, completed), nil
}

func (r Run) TurnInterrupted(escalated bool, at time.Time) (Run, []Event, error) {
	if err := r.require("interrupt a turn", RunStateLive); err != nil {
		return r, nil, err
	}
	return r, []Event{RunTurnInterrupted{RunID: r.id, Escalated: escalated, At: at}}, nil
}

func (r Run) OpenApproval(req ApprovalRequest, at time.Time) (Run, []Event, error) {
	if err := r.require("open an approval", RunStateLive); err != nil {
		return r, nil, err
	}
	if slices.ContainsFunc(r.approvals, func(a Approval) bool { return a.id == req.ID || a.toolUseID == req.ToolUseID }) {
		return r, nil, conflict("an approval for this tool call already exists")
	}
	opened, err := openApproval(req, at)
	if err != nil {
		return r, nil, err
	}
	r.approvals = append(slices.Clone(r.approvals), opened)
	event := ApprovalOpened{
		RunID: r.id, ApprovalID: opened.id, ToolUseID: opened.toolUseID, Tool: opened.tool, Input: clip(string(opened.input), maxEventInput),
		Hash: opened.hash, Tier: opened.tier, Cause: opened.cause, Rules: slices.Clone(opened.rules), Keeps: slices.Clone(opened.keeps), ExpiresAt: opened.expiresAt, At: at,
	}
	return r, []Event{event}, nil
}

func (r Run) DecideApproval(id ApprovalID, decision ApprovalDecision, note string, at time.Time) (Run, []Event, error) {
	return r.closeOne(id, func(a Approval) (Approval, error) { return a.decide(decision, note, at) }, decidedEvent(r.id, at))
}

func decidedEvent(run RunID, at time.Time) func(Approval) Event {
	return func(a Approval) Event {
		decided := ApprovalDecided{RunID: run, ApprovalID: a.id, ToolUseID: a.toolUseID, Decision: a.decision, Keep: a.keep, Note: a.note, At: at}
		if a.keep != "" {
			decided.Rules = slices.Clone(a.rules)
		}
		return decided
	}
}

func (r Run) ExpireApproval(id ApprovalID, reason CloseReason, at time.Time) (Run, []Event, error) {
	return r.closeOne(id, func(a Approval) (Approval, error) { return a.expire(reason, at), nil }, func(a Approval) Event {
		return ApprovalExpired{RunID: r.id, ApprovalID: a.id, ToolUseID: a.toolUseID, Reason: reason, At: at}
	})
}

func (r Run) closeOne(id ApprovalID, close func(Approval) (Approval, error), event func(Approval) Event) (Run, []Event, error) {
	i := slices.IndexFunc(r.approvals, func(a Approval) bool { return a.id == id })
	if i < 0 {
		return r, nil, NotFound("approval", id)
	}
	if state := r.approvals[i].state; state != ApprovalStateOpen {
		return r, nil, conflict("approval is already " + string(state))
	}
	closed, err := close(r.approvals[i])
	if err != nil {
		return r, nil, err
	}
	r.approvals = slices.Clone(r.approvals)
	r.approvals[i] = closed
	return r, []Event{event(closed)}, nil
}

func (r Run) closeApprovals(reason CloseReason, at time.Time) (Run, []Event) {
	var events []Event
	r.approvals = slices.Clone(r.approvals)
	for i, a := range r.approvals {
		if a.IsOpen() {
			r.approvals[i] = a.expire(reason, at)
			events = append(events, ApprovalExpired{RunID: r.id, ApprovalID: a.id, ToolUseID: a.toolUseID, Reason: reason, At: at})
		}
	}
	return r, events
}
