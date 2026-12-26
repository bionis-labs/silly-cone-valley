package domain

import "time"

type MessageRole string

const (
	RoleAssistant MessageRole = "assistant"
	RoleOwner     MessageRole = "owner"
)

const (
	maxMessageText    = 4096
	maxRunMessageText = 256 << 10
)

type RunScope struct{ RunID RunID }

func (s RunScope) RunIdentity() RunID { return s.RunID }

func RunOf(e Event) (RunID, bool) {
	scoped, ok := e.(interface{ RunIdentity() RunID })
	if !ok {
		return "", false
	}
	return scoped.RunIdentity(), true
}

type RunStarted struct {
	RunScope
	PersonaID      PersonaID
	Workspace      string
	Model          string
	Window         int
	Confined       bool
	Session        string
	ResumesSession bool
	Detached       bool
	Skills         []OfferedSkill
	At             time.Time
}

func (RunStarted) EventName() string { return "run.started" }

func (e RunStarted) OccurredAt() time.Time { return e.At }

type RunInitValidated struct {
	RunScope
	CLIVersion     string
	Tools          []string
	PermissionMode string
	Note           string
	At             time.Time
}

func (RunInitValidated) EventName() string { return "run.init.validated" }

func (e RunInitValidated) OccurredAt() time.Time { return e.At }

type RunMessage struct {
	RunScope
	Role MessageRole
	Text string
	At   time.Time
}

func (RunMessage) EventName() string { return "run.message" }

func (e RunMessage) OccurredAt() time.Time { return e.At }

type RunTurnCompleted struct {
	RunScope
	IsError        bool
	TerminalReason string
	Turns          int
	Usage          TokenUsage
	Context        int
	At             time.Time
}

type RunCompacted struct {
	RunScope
	Result    string
	PreTokens int
	Detail    string
	At        time.Time
}

const (
	CompactionDone   = "done"
	CompactionFailed = "failed"
)

func (RunCompacted) EventName() string { return "run.compacted" }

func (e RunCompacted) OccurredAt() time.Time { return e.At }

func (RunTurnCompleted) EventName() string { return "run.turn.completed" }

func (e RunTurnCompleted) OccurredAt() time.Time { return e.At }

type RunTurnInterrupted struct {
	RunScope
	Escalated bool
	At        time.Time
}

func (RunTurnInterrupted) EventName() string { return "run.turn.interrupted" }

func (e RunTurnInterrupted) OccurredAt() time.Time { return e.At }

type RunInterrupted struct {
	RunScope
	Reason InterruptReason
	At     time.Time
}

func (RunInterrupted) EventName() string { return "run.interrupted" }

func (e RunInterrupted) OccurredAt() time.Time { return e.At }

type RunHibernated struct {
	RunScope
	At time.Time
}

func (RunHibernated) EventName() string { return "run.hibernated" }

func (e RunHibernated) OccurredAt() time.Time { return e.At }

type RunResumed struct {
	RunScope
	CLIVersion string
	Note       string
	At         time.Time
}

func (RunResumed) EventName() string { return "run.resumed" }

func (e RunResumed) OccurredAt() time.Time { return e.At }

type RunEnded struct {
	RunScope
	Outcome  Outcome
	ExitCode int
	Swept    int
	At       time.Time
}

func (RunEnded) EventName() string { return "run.ended" }

func (e RunEnded) OccurredAt() time.Time { return e.At }

type ToolRequested struct {
	RunScope
	ToolUseID string
	Tool      string
	Input     string
	InputHash string
	Verdict   Verdict
	Tier      Tier
	At        time.Time
}

func (ToolRequested) EventName() string { return "tool.requested" }

func (e ToolRequested) OccurredAt() time.Time { return e.At }

type ToolCompleted struct {
	RunScope
	ToolUseID string
	IsError   bool
	Size      int
	Preview   string
	At        time.Time
}

func (ToolCompleted) EventName() string { return "tool.completed" }

func (e ToolCompleted) OccurredAt() time.Time { return e.At }

type RunBreakerTripped struct {
	RunScope
	Breaker  BreakerKind
	Action   BreakerAction
	Tool     string
	Count    int
	Detail   string
	Enforced bool
	At       time.Time
}

func (RunBreakerTripped) EventName() string { return "run.breaker_tripped" }

func (e RunBreakerTripped) OccurredAt() time.Time { return e.At }

type ApprovalOpened struct {
	RunScope
	ApprovalID ApprovalID
	ToolUseID  string
	Tool       string
	Input      string
	Hash       string
	Tier       Tier
	Cause      ApprovalCause
	Rules      []string
	Keeps      []ApprovalKeep
	ExpiresAt  time.Time
	At         time.Time
}

func (ApprovalOpened) EventName() string { return "approval.opened" }

func (e ApprovalOpened) OccurredAt() time.Time { return e.At }

type ApprovalDecided struct {
	RunScope
	ApprovalID ApprovalID
	ToolUseID  string
	Decision   ApprovalDecision
	Keep       ApprovalKeep
	Rules      []string
	Note       string
	At         time.Time
}

func (ApprovalDecided) EventName() string { return "approval.decided" }

func (e ApprovalDecided) OccurredAt() time.Time { return e.At }

type ApprovalExpired struct {
	RunScope
	ApprovalID ApprovalID
	ToolUseID  string
	Reason     CloseReason
	At         time.Time
}

func (ApprovalExpired) EventName() string { return "approval.expired" }

func (e ApprovalExpired) OccurredAt() time.Time { return e.At }

type RuntimeUnknownEvent struct {
	RunScope
	Raw string
	At  time.Time
}

func (RuntimeUnknownEvent) EventName() string { return "runtime.unknown_event" }

func (e RuntimeUnknownEvent) OccurredAt() time.Time { return e.At }

func (r Run) Compacted(result string, preTokens int, detail string, at time.Time) RunCompacted {
	return RunCompacted{RunID: r.id, Result: result, PreTokens: preTokens, Detail: clip(detail, maxMessageText), At: at}
}

type BackgroundWork struct {
	ID          string
	Description string
	StartedAt   time.Time
}

type RunBackgroundChanged struct {
	RunScope
	Work []BackgroundWork
	At   time.Time
}

func (RunBackgroundChanged) EventName() string { return "run.background_changed" }

func (e RunBackgroundChanged) OccurredAt() time.Time { return e.At }

func (r Run) BackgroundChanged(work []BackgroundWork, at time.Time) RunBackgroundChanged {
	shown := make([]BackgroundWork, len(work))
	for i, w := range work {
		shown[i] = BackgroundWork{ID: w.ID, Description: clip(scrubSecrets(w.Description), maxEventPreview), StartedAt: w.StartedAt}
	}
	return RunBackgroundChanged{RunID: r.id, Work: shown, At: at}
}

func (r Run) BreakerTripped(trip BreakerTrip, enforced bool, at time.Time) RunBreakerTripped {
	return RunBreakerTripped{RunID: r.id, Breaker: trip.Breaker, Action: trip.Action, Tool: trip.Tool, Count: trip.Count, Detail: clip(trip.Detail, maxMessageText), Enforced: enforced, At: at}
}

func (r Run) Said(role MessageRole, text string, at time.Time) RunMessage {
	return RunMessage{RunID: r.id, Role: role, Text: clip(text, maxRunMessageText), At: at}
}

func (r Run) ToolWasRequested(toolUseID, tool string, input []byte, decision PolicyDecision, at time.Time) ToolRequested {
	return ToolRequested{RunID: r.id, ToolUseID: toolUseID, Tool: tool, Input: clip(string(input), maxEventInput), InputHash: hashOf(input), Verdict: decision.Verdict, Tier: decision.Tier, At: at}
}

func (r Run) ToolCompleted(toolUseID string, isError bool, size int, output string, at time.Time) ToolCompleted {
	return ToolCompleted{RunID: r.id, ToolUseID: toolUseID, IsError: isError, Size: size, Preview: clip(scrubSecrets(output), maxEventPreview), At: at}
}

func (r Run) RuntimeSaidSomethingUnknown(raw []byte, at time.Time) RuntimeUnknownEvent {
	return RuntimeUnknownEvent{RunID: r.id, Raw: clip(string(raw), maxEventInput), At: at}
}
