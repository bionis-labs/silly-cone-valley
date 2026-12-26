package sqlite

import (
	"encoding/json/v2"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type runPayload struct {
	RunID string `json:"run_id"`
}

type runStartedPayload struct {
	runPayload
	PersonaID string            `json:"persona_id"`
	Workspace string            `json:"workspace"`
	Model     string            `json:"model"`
	Window    int               `json:"window,omitzero"`
	Confined  bool              `json:"confined"`
	Session   string            `json:"session,omitempty"`
	Resumes   bool              `json:"resumes_session,omitempty"`
	Detached  bool              `json:"detached,omitempty"`
	Skills    []skillRefPayload `json:"skills,omitempty"`
}

type skillRefPayload struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

type runInitValidatedPayload struct {
	runPayload
	CLIVersion     string   `json:"cli_version"`
	Tools          []string `json:"tools"`
	PermissionMode string   `json:"permission_mode"`
	Note           string   `json:"note,omitempty"`
}

type runMessagePayload struct {
	runPayload
	Role string `json:"role"`
	Text string `json:"text"`
}

type runTurnCompletedPayload struct {
	runPayload
	IsError        bool    `json:"is_error"`
	TerminalReason string  `json:"terminal_reason"`
	Turns          int     `json:"turns"`
	Input          int     `json:"input"`
	Output         int     `json:"output"`
	CacheRead      int     `json:"cache_read"`
	CacheWrite     int     `json:"cache_write"`
	CostUSD        float64 `json:"cost_usd"`
	Context        int     `json:"context,omitempty"`
}

type backgroundWorkPayload struct {
	ID          string    `json:"id"`
	Description string    `json:"description"`
	StartedAt   time.Time `json:"started_at"`
}

type runBackgroundChangedPayload struct {
	runPayload
	Work []backgroundWorkPayload `json:"work"`
}

type runCompactedPayload struct {
	runPayload
	Result    string `json:"result"`
	PreTokens int    `json:"pre_tokens"`
	Detail    string `json:"detail"`
}

type runBreakerTrippedPayload struct {
	runPayload
	Breaker  string `json:"breaker"`
	Action   string `json:"action"`
	Tool     string `json:"tool"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
	Enforced bool   `json:"enforced"`
}

type runTurnInterruptedPayload struct {
	runPayload
	Escalated bool `json:"escalated"`
}

type runInterruptedPayload struct {
	runPayload
	Reason string `json:"reason"`
}

type runResumedPayload struct {
	runPayload
	CLIVersion string `json:"cli_version"`
	Note       string `json:"note,omitempty"`
}

type runEndedPayload struct {
	runPayload
	Outcome  string `json:"outcome"`
	ExitCode int    `json:"exit_code"`
	Swept    int    `json:"swept"`
}

type toolRequestedPayload struct {
	runPayload
	ToolUseID string `json:"tool_use_id"`
	Tool      string `json:"tool"`
	Input     string `json:"input"`
	InputHash string `json:"input_hash"`
	Verdict   string `json:"verdict"`
	Tier      string `json:"tier"`
}

type toolCompletedPayload struct {
	runPayload
	ToolUseID string `json:"tool_use_id"`
	IsError   bool   `json:"is_error"`
	Size      int    `json:"size"`
	Preview   string `json:"preview"`
}

type approvalOpenedPayload struct {
	runPayload
	ApprovalID string   `json:"approval_id"`
	ToolUseID  string   `json:"tool_use_id"`
	Tool       string   `json:"tool"`
	Input      string   `json:"input"`
	Hash       string   `json:"hash"`
	Tier       string   `json:"tier"`
	Reason     string   `json:"reason,omitempty"`
	Rules      []string `json:"rules,omitempty"`
	Keeps      []string `json:"keeps,omitempty"`
	ExpiresAt  string   `json:"expires_at"`
}

type approvalDecidedPayload struct {
	runPayload
	ApprovalID string   `json:"approval_id"`
	ToolUseID  string   `json:"tool_use_id"`
	Decision   string   `json:"decision"`
	Keep       string   `json:"keep,omitempty"`
	Rules      []string `json:"rules,omitempty"`
	Note       string   `json:"note"`
}

type approvalExpiredPayload struct {
	runPayload
	ApprovalID string `json:"approval_id"`
	ToolUseID  string `json:"tool_use_id"`
	Reason     string `json:"reason"`
}

type runtimeUnknownPayload struct {
	runPayload
	Raw string `json:"raw"`
}

// shortcut: enum strings (roles, outcomes, reasons, verdicts) are cast, not re-validated, on read, add Parse functions when the log can hold data this code did not write
func encodeRunEvent(e domain.Event) (any, bool) {
	id, ok := domain.RunOf(e)
	if !ok {
		return nil, false
	}
	run := runPayload{RunID: id.String()}
	switch e := e.(type) {
	case domain.RunStarted:
		return runStartedPayload{run, e.PersonaID.String(), e.Workspace, e.Model, e.Window, e.Confined, e.Session, e.ResumesSession, e.Detached, skillRefPayloads(e.Skills)}, true
	case domain.RunInitValidated:
		return runInitValidatedPayload{run, e.CLIVersion, e.Tools, e.PermissionMode, e.Note}, true
	case domain.RunMessage:
		return runMessagePayload{run, string(e.Role), e.Text}, true
	case domain.RunTurnCompleted:
		return runTurnCompletedPayload{run, e.IsError, e.TerminalReason, e.Turns, e.Usage.Input, e.Usage.Output, e.Usage.CacheRead, e.Usage.CacheWrite, e.Usage.CostUSD, e.Context}, true
	case domain.RunCompacted:
		return runCompactedPayload{run, e.Result, e.PreTokens, e.Detail}, true
	case domain.RunBackgroundChanged:
		work := make([]backgroundWorkPayload, len(e.Work))
		for i, w := range e.Work {
			work[i] = backgroundWorkPayload(w)
		}
		return runBackgroundChangedPayload{run, work}, true
	case domain.RunBreakerTripped:
		return runBreakerTrippedPayload{run, string(e.Breaker), string(e.Action), e.Tool, e.Count, e.Detail, e.Enforced}, true
	case domain.RunTurnInterrupted:
		return runTurnInterruptedPayload{run, e.Escalated}, true
	case domain.RunInterrupted:
		return runInterruptedPayload{run, string(e.Reason)}, true
	case domain.RunHibernated:
		return run, true
	case domain.RunResumed:
		return runResumedPayload{run, e.CLIVersion, e.Note}, true
	case domain.RunEnded:
		return runEndedPayload{run, string(e.Outcome), e.ExitCode, e.Swept}, true
	case domain.ToolRequested:
		return toolRequestedPayload{run, e.ToolUseID, e.Tool, e.Input, e.InputHash, string(e.Verdict), e.Tier.String()}, true
	case domain.ToolCompleted:
		return toolCompletedPayload{run, e.ToolUseID, e.IsError, e.Size, e.Preview}, true
	case domain.ApprovalOpened:
		return approvalOpenedPayload{run, e.ApprovalID.String(), e.ToolUseID, e.Tool, e.Input, e.Hash, e.Tier.String(), string(e.Cause), e.Rules, keepNames(e.Keeps), e.ExpiresAt.UTC().Format(time.RFC3339Nano)}, true
	case domain.ApprovalDecided:
		return approvalDecidedPayload{run, e.ApprovalID.String(), e.ToolUseID, string(e.Decision), string(e.Keep), e.Rules, e.Note}, true
	case domain.ApprovalExpired:
		return approvalExpiredPayload{run, e.ApprovalID.String(), e.ToolUseID, string(e.Reason)}, true
	case domain.RuntimeUnknownEvent:
		return runtimeUnknownPayload{run, e.Raw}, true
	}
	return nil, false
}

func decodeRunEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := runDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}

type decoder func(payload string, at time.Time) (domain.Event, error)

var runDecoders = map[string]decoder{
	"run.started":            decodeRunStarted,
	"run.init.validated":     decodeScoped(runInitValidated),
	"run.message":            decodeScoped(runMessage),
	"run.turn.completed":     decodeScoped(runTurnCompleted),
	"run.compacted":          decodeScoped(runCompacted),
	"run.background_changed": decodeScoped(runBackgroundChanged),
	"run.breaker_tripped":    decodeScoped(runBreakerTripped),
	"run.turn.interrupted":   decodeScoped(runTurnInterrupted),
	"run.interrupted":        decodeScoped(runInterrupted),
	"run.hibernated":         decodeScoped(runHibernated),
	"run.resumed":            decodeScoped(runResumed),
	"run.ended":              decodeScoped(runEnded),
	"tool.requested":         decodeScoped(toolRequested),
	"tool.completed":         decodeScoped(toolCompleted),
	"approval.opened":        decodeScoped(approvalOpened),
	"approval.decided":       decodeScoped(approvalDecided),
	"approval.expired":       decodeScoped(approvalExpired),
	"runtime.unknown_event":  decodeScoped(runtimeUnknown),
}

type scoped interface{ runID() string }

func (p runPayload) runID() string { return p.RunID }

func decodePayload[P any](payload string) (P, error) {
	var p P
	err := json.Unmarshal([]byte(payload), &p)
	return p, err
}

func decodeScoped[P scoped](build func(p P, s domain.RunScope, at time.Time) (domain.Event, error)) decoder {
	return func(payload string, at time.Time) (domain.Event, error) {
		p, err := decodePayload[P](payload)
		if err != nil {
			return nil, err
		}
		id, err := domain.ParseRunID(p.runID())
		if err != nil {
			return nil, err
		}
		return build(p, domain.RunScope{RunID: id}, at)
	}
}

func decodeRunStarted(payload string, at time.Time) (domain.Event, error) {
	p, err := decodePayload[runStartedPayload](payload)
	if err != nil {
		return nil, err
	}
	id, err := domain.ParseRunID(p.RunID)
	if err != nil {
		return nil, err
	}
	persona, err := domain.ParsePersonaID(p.PersonaID)
	if err != nil {
		return nil, err
	}
	workspace, err := domain.ParseWorkspace(p.Workspace)
	if err != nil {
		return nil, err
	}
	model, err := domain.ParseModel(p.Model)
	if err != nil {
		return nil, err
	}
	skills, err := skillRefsOf(p.Skills)
	if err != nil {
		return nil, err
	}
	return domain.RunStarted{RunID: id, PersonaID: persona, Workspace: workspace.String(), Model: model.String(), Window: p.Window, Confined: p.Confined, Session: p.Session, ResumesSession: p.Resumes, Detached: p.Detached, Skills: skills, At: at}, nil
}

func skillRefPayloads(refs []domain.OfferedSkill) []skillRefPayload {
	var out []skillRefPayload
	for _, r := range refs {
		out = append(out, skillRefPayload{ID: r.ID.String(), Hash: r.Hash})
	}
	return out
}

func skillRefsOf(payloads []skillRefPayload) ([]domain.OfferedSkill, error) {
	var out []domain.OfferedSkill
	for _, p := range payloads {
		id, err := domain.ParseSkillID(p.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.OfferedSkill{ID: id, Hash: p.Hash})
	}
	return out, nil
}

func runInitValidated(p runInitValidatedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunInitValidated{RunScope: s, CLIVersion: p.CLIVersion, Tools: p.Tools, PermissionMode: p.PermissionMode, Note: p.Note, At: at}, nil
}

func runMessage(p runMessagePayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunMessage{RunScope: s, Role: domain.MessageRole(p.Role), Text: p.Text, At: at}, nil
}

func runTurnCompleted(p runTurnCompletedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	usage := domain.TokenUsage{Input: p.Input, Output: p.Output, CacheRead: p.CacheRead, CacheWrite: p.CacheWrite, CostUSD: p.CostUSD}
	return domain.RunTurnCompleted{RunScope: s, IsError: p.IsError, TerminalReason: p.TerminalReason, Turns: p.Turns, Usage: usage, Context: p.Context, At: at}, nil
}

func runCompacted(p runCompactedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunCompacted{RunScope: s, Result: p.Result, PreTokens: p.PreTokens, Detail: p.Detail, At: at}, nil
}

func runBackgroundChanged(p runBackgroundChangedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	work := make([]domain.BackgroundWork, len(p.Work))
	for i, w := range p.Work {
		work[i] = domain.BackgroundWork(w)
	}
	return domain.RunBackgroundChanged{RunScope: s, Work: work, At: at}, nil
}

func runBreakerTripped(p runBreakerTrippedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunBreakerTripped{RunScope: s, Breaker: domain.BreakerKind(p.Breaker), Action: domain.BreakerAction(p.Action), Tool: p.Tool, Count: p.Count, Detail: p.Detail, Enforced: p.Enforced, At: at}, nil
}

func runTurnInterrupted(p runTurnInterruptedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunTurnInterrupted{RunScope: s, Escalated: p.Escalated, At: at}, nil
}

func runInterrupted(p runInterruptedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunInterrupted{RunScope: s, Reason: domain.InterruptReason(p.Reason), At: at}, nil
}

func runHibernated(_ runPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunHibernated{RunScope: s, At: at}, nil
}

func runResumed(p runResumedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunResumed{RunScope: s, CLIVersion: p.CLIVersion, Note: p.Note, At: at}, nil
}

func runEnded(p runEndedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RunEnded{RunScope: s, Outcome: domain.Outcome(p.Outcome), ExitCode: p.ExitCode, Swept: p.Swept, At: at}, nil
}

func toolRequested(p toolRequestedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	tier, err := domain.ParseTier(p.Tier)
	if err != nil {
		return nil, err
	}
	return domain.ToolRequested{RunScope: s, ToolUseID: p.ToolUseID, Tool: p.Tool, Input: p.Input, InputHash: p.InputHash, Verdict: domain.Verdict(p.Verdict), Tier: tier, At: at}, nil
}

func toolCompleted(p toolCompletedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.ToolCompleted{RunScope: s, ToolUseID: p.ToolUseID, IsError: p.IsError, Size: p.Size, Preview: p.Preview, At: at}, nil
}

func approvalOpened(p approvalOpenedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	id, err := domain.ParseApprovalID(p.ApprovalID)
	if err != nil {
		return nil, err
	}
	tier, err := domain.ParseTier(p.Tier)
	if err != nil {
		return nil, err
	}
	cause, err := domain.ParseApprovalCause(p.Reason)
	if err != nil {
		return nil, err
	}
	expires, err := time.Parse(time.RFC3339Nano, p.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return domain.ApprovalOpened{RunScope: s, ApprovalID: id, ToolUseID: p.ToolUseID, Tool: p.Tool, Input: p.Input, Hash: p.Hash, Tier: tier, Cause: cause, Rules: p.Rules, Keeps: knownKeeps(p.Keeps), ExpiresAt: expires.UTC(), At: at}, nil
}

func approvalDecided(p approvalDecidedPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	id, err := domain.ParseApprovalID(p.ApprovalID)
	if err != nil {
		return nil, err
	}
	decision, err := domain.ParseApprovalDecision(p.Decision)
	if err != nil {
		return nil, err
	}
	return domain.ApprovalDecided{RunScope: s, ApprovalID: id, ToolUseID: p.ToolUseID, Decision: decision, Keep: knownKeep(p.Keep), Rules: p.Rules, Note: p.Note, At: at}, nil
}

func approvalExpired(p approvalExpiredPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	id, err := domain.ParseApprovalID(p.ApprovalID)
	if err != nil {
		return nil, err
	}
	return domain.ApprovalExpired{RunScope: s, ApprovalID: id, ToolUseID: p.ToolUseID, Reason: domain.CloseReason(p.Reason), At: at}, nil
}

func runtimeUnknown(p runtimeUnknownPayload, s domain.RunScope, at time.Time) (domain.Event, error) {
	return domain.RuntimeUnknownEvent{RunScope: s, Raw: p.Raw, At: at}, nil
}

func knownKeep(stored string) domain.ApprovalKeep {
	keep, err := domain.ParseApprovalKeep(stored)
	if err != nil {
		return ""
	}
	return keep
}

func knownKeeps(stored []string) []domain.ApprovalKeep {
	var keeps []domain.ApprovalKeep
	for _, s := range stored {
		if keep := knownKeep(s); keep != "" {
			keeps = append(keeps, keep)
		}
	}
	return keeps
}

func keepNames(keeps []domain.ApprovalKeep) []string {
	var names []string
	for _, k := range keeps {
		names = append(names, string(k))
	}
	return names
}

func joinKeeps(keeps []domain.ApprovalKeep) string { return strings.Join(keepNames(keeps), ",") }

func splitRules(stored string) []string {
	if stored == "" {
		return nil
	}
	return strings.Split(stored, "\n")
}
