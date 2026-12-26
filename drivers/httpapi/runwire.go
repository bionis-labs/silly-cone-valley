package httpapi

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type runStartedData struct {
	RunID     string         `json:"run_id"`
	PersonaID string         `json:"persona_id"`
	Workspace string         `json:"workspace"`
	Model     string         `json:"model"`
	Confined  bool           `json:"confined"`
	Skills    []skillRefData `json:"skills,omitempty"`
}

type skillRefData struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

type runInitValidatedData struct {
	RunID          string   `json:"run_id"`
	CLIVersion     string   `json:"cli_version"`
	Tools          []string `json:"tools"`
	PermissionMode string   `json:"permission_mode"`
	Note           string   `json:"note,omitempty"`
}

type runMessageData struct {
	RunID string `json:"run_id"`
	Role  string `json:"role"`
	Text  string `json:"text"`
}

type runTurnCompletedData struct {
	RunID          string  `json:"run_id"`
	IsError        bool    `json:"is_error"`
	TerminalReason string  `json:"terminal_reason"`
	Turns          int     `json:"turns"`
	Input          int     `json:"input"`
	Output         int     `json:"output"`
	CacheRead      int     `json:"cache_read"`
	CacheWrite     int     `json:"cache_write"`
	CostUSD        float64 `json:"cost_usd"`
	ContextTokens  int     `json:"context_tokens"`
}

type runCompactedData struct {
	RunID     string `json:"run_id"`
	Result    string `json:"result"`
	PreTokens int    `json:"pre_tokens"`
	Detail    string `json:"detail"`
}

type runBreakerTrippedData struct {
	RunID    string `json:"run_id"`
	Breaker  string `json:"breaker"`
	Action   string `json:"action"`
	Tool     string `json:"tool"`
	Count    int    `json:"count"`
	Detail   string `json:"detail"`
	Enforced bool   `json:"enforced"`
}

type runTurnInterruptedData struct {
	RunID     string `json:"run_id"`
	Escalated bool   `json:"escalated"`
}

type runInterruptedData struct {
	RunID  string `json:"run_id"`
	Reason string `json:"reason"`
}

type runOnlyData struct {
	RunID string `json:"run_id"`
}

type runResumedData struct {
	RunID      string `json:"run_id"`
	CLIVersion string `json:"cli_version"`
	Note       string `json:"note,omitempty"`
}

type runEndedData struct {
	RunID    string `json:"run_id"`
	Outcome  string `json:"outcome"`
	ExitCode int    `json:"exit_code"`
	Swept    int    `json:"swept"`
}

type toolRequestedData struct {
	RunID     string `json:"run_id"`
	ToolUseID string `json:"tool_use_id"`
	Tool      string `json:"tool"`
	Input     string `json:"input"`
	InputHash string `json:"input_hash"`
	Verdict   string `json:"verdict"`
	Tier      string `json:"tier"`
}

type toolCompletedData struct {
	RunID     string `json:"run_id"`
	ToolUseID string `json:"tool_use_id"`
	IsError   bool   `json:"is_error"`
	Size      int    `json:"size"`
	Preview   string `json:"preview"`
}

type approvalOpenedData struct {
	RunID      string   `json:"run_id"`
	ApprovalID string   `json:"approval_id"`
	ToolUseID  string   `json:"tool_use_id"`
	Tool       string   `json:"tool"`
	Input      string   `json:"input"`
	Hash       string   `json:"hash"`
	Tier       string   `json:"tier"`
	Reason     string   `json:"reason"`
	Rules      []string `json:"rules"`
	Keeps      []string `json:"keeps"`
	ExpiresAt  string   `json:"expires_at"`
}

type backgroundWorkDTO struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	StartedAt   string `json:"started_at"`
}

type runBackgroundChangedData struct {
	RunID string              `json:"run_id"`
	Work  []backgroundWorkDTO `json:"work"`
}

func backgroundDTOs(work []domain.BackgroundWork) []backgroundWorkDTO {
	out := make([]backgroundWorkDTO, len(work))
	for i, w := range work {
		out[i] = backgroundWorkDTO{ID: w.ID, Description: w.Description, StartedAt: wireTime(w.StartedAt)}
	}
	return out
}

type approvalDecidedData struct {
	RunID      string   `json:"run_id"`
	ApprovalID string   `json:"approval_id"`
	ToolUseID  string   `json:"tool_use_id"`
	Decision   string   `json:"decision"`
	Keep       string   `json:"keep"`
	Rules      []string `json:"rules"`
	Note       string   `json:"note"`
}

type approvalExpiredData struct {
	RunID      string `json:"run_id"`
	ApprovalID string `json:"approval_id"`
	ToolUseID  string `json:"tool_use_id"`
	Reason     string `json:"reason"`
}

type runtimeUnknownData struct {
	RunID string `json:"run_id"`
	Raw   string `json:"raw"`
}

func runEventData(e domain.Event) (any, bool) {
	id, ok := domain.RunOf(e)
	if !ok {
		return nil, false
	}
	run := id.String()
	switch e := e.(type) {
	case domain.RunStarted:
		var skills []skillRefData
		for _, r := range e.Skills {
			skills = append(skills, skillRefData{ID: r.ID.String(), Hash: r.Hash})
		}
		return runStartedData{run, e.PersonaID.String(), e.Workspace, e.Model, e.Confined, skills}, true
	case domain.RunInitValidated:
		return runInitValidatedData{run, e.CLIVersion, e.Tools, e.PermissionMode, e.Note}, true
	case domain.RunMessage:
		return runMessageData{run, string(e.Role), e.Text}, true
	case domain.RunTurnCompleted:
		return runTurnCompletedData{run, e.IsError, e.TerminalReason, e.Turns, e.Usage.Input, e.Usage.Output, e.Usage.CacheRead, e.Usage.CacheWrite, e.Usage.CostUSD, e.Context}, true
	case domain.RunCompacted:
		return runCompactedData{run, e.Result, e.PreTokens, e.Detail}, true
	case domain.RunBackgroundChanged:
		return runBackgroundChangedData{run, backgroundDTOs(e.Work)}, true
	case domain.RunBreakerTripped:
		return runBreakerTrippedData{run, string(e.Breaker), string(e.Action), e.Tool, e.Count, e.Detail, e.Enforced}, true
	case domain.RunTurnInterrupted:
		return runTurnInterruptedData{run, e.Escalated}, true
	case domain.RunInterrupted:
		return runInterruptedData{run, string(e.Reason)}, true
	case domain.RunHibernated:
		return runOnlyData{run}, true
	case domain.RunResumed:
		return runResumedData{run, e.CLIVersion, e.Note}, true
	case domain.RunEnded:
		return runEndedData{run, string(e.Outcome), e.ExitCode, e.Swept}, true
	case domain.ToolRequested:
		return toolRequestedData{run, e.ToolUseID, e.Tool, e.Input, e.InputHash, string(e.Verdict), e.Tier.String()}, true
	case domain.ToolCompleted:
		return toolCompletedData{run, e.ToolUseID, e.IsError, e.Size, e.Preview}, true
	case domain.ApprovalOpened:
		return approvalOpenedData{run, e.ApprovalID.String(), e.ToolUseID, e.Tool, e.Input, e.Hash, e.Tier.String(), e.Cause.String(), nonNil(e.Rules), keepsOf(e.Keeps), e.ExpiresAt.UTC().Format(time.RFC3339Nano)}, true
	case domain.ApprovalDecided:
		return approvalDecidedData{run, e.ApprovalID.String(), e.ToolUseID, string(e.Decision), string(e.Keep), nonNil(e.Rules), e.Note}, true
	case domain.ApprovalExpired:
		return approvalExpiredData{run, e.ApprovalID.String(), e.ToolUseID, string(e.Reason)}, true
	case domain.RuntimeUnknownEvent:
		return runtimeUnknownData{run, e.Raw}, true
	}
	return nil, false
}

func keepsOf(keeps []domain.ApprovalKeep) []string {
	names := make([]string, 0, len(keeps))
	for _, k := range keeps {
		names = append(names, string(k))
	}
	return names
}
