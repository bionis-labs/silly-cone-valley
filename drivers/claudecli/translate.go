package claudecli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

var quietSystem = []string{
	"hook_started", "hook_progress", "hook_response", "informational",
	"permission_denied", "task_started", "task_progress", "task_notification", "task_updated", "task_summary",
	"model_refusal_fallback", "model_refusal_no_fallback", "worker_shutting_down",
}

var authFailureMarkers = []string{"Not logged in", "Failed to authenticate", "OAuth session expired", "authentication_error"}

func translate(l line, raw []byte) []run.Event {
	var events []run.Event
	var err error
	switch l.Type {
	case "system":
		events, err = translateSystem(l, raw)
	case "assistant":
		events, err = translateAssistant(raw)
	case "user":
		events, err = translateUser(raw)
	case "stream_event":
		events, err = translateDelta(raw)
	case "result":
		events, err = translateResult(raw)
	case "rate_limit_event":
		events, err = translateRateLimit(raw)
	default:
		return []run.Event{run.Unknown{Raw: raw}}
	}
	if err != nil {
		return []run.Event{run.Unknown{Raw: raw}}
	}
	return events
}

func translateSystem(l line, raw []byte) ([]run.Event, error) {
	switch {
	case l.Subtype == "init":
		return translateInit(raw)
	case l.Subtype == "api_retry":
		var r retryLine
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		return []run.Event{run.Status{Kind: run.StatusRetrying, Detail: fmt.Sprintf("attempt %d: %s", r.Attempt, r.Error)}}, nil
	case l.Subtype == "status":
		return translateStatus(raw)
	case l.Subtype == "background_tasks_changed":
		return translateBackground(raw)
	case l.Subtype == "compact_boundary":
		var c compactBoundaryLine
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, err
		}
		return []run.Event{run.Status{Kind: run.StatusCompacted, Tokens: c.Metadata.PreTokens, Detail: c.Metadata.Trigger}}, nil
	case slices.Contains(quietSystem, l.Subtype):
		return nil, nil
	}
	return []run.Event{run.Unknown{Raw: raw}}, nil
}

func translateBackground(raw []byte) ([]run.Event, error) {
	var b backgroundLine
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, err
	}
	var changed run.BackgroundChanged
	for _, t := range b.Tasks {
		if !t.Ambient {
			changed.Work = append(changed.Work, domain.BackgroundWork{ID: t.ID, Description: t.Description, StartedAt: time.UnixMilli(t.StartTime).UTC()})
		}
	}
	return []run.Event{changed}, nil
}

func translateStatus(raw []byte) ([]run.Event, error) {
	var s statusLine
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	switch {
	case s.CompactResult == "failed":
		return []run.Event{run.Status{Kind: run.StatusCompactFail, Detail: s.CompactError}}, nil
	case s.Status == "compacting":
		return []run.Event{run.Status{Kind: run.StatusCompacting}}, nil
	}
	return nil, nil
}

func translateInit(raw []byte) ([]run.Event, error) {
	var i initLine
	if err := json.Unmarshal(raw, &i); err != nil {
		return nil, err
	}
	servers := make(map[string]string, len(i.MCPServers))
	for _, s := range i.MCPServers {
		servers[s.Name] = s.Status
	}
	return []run.Event{run.SessionStarted{
		SessionID: i.SessionID, Model: i.Model, Tools: i.Tools, MCPServers: servers,
		PermissionMode: i.PermissionMode, APIKeySource: i.APIKeySource, Capabilities: i.Capabilities,
	}}, nil
}

func translateAssistant(raw []byte) ([]run.Event, error) {
	var m messageLine
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	var events []run.Event
	if u := m.Message.Usage; m.ParentToolUseID == "" && u.InputTokens+u.CacheReadInputTokens+u.CacheCreationInputTokens > 0 {
		events = append(events, run.Context{Tokens: u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens})
	}
	for _, b := range m.Message.Content {
		switch b.Type {
		case "text":
			events = append(events, run.Message{Role: "assistant", Text: b.Text})
		case "tool_use":
			events = append(events, run.ToolRequested{ToolUseID: b.ID, Tool: b.Name, Input: []byte(b.Input)})
		}
	}
	return events, nil
}

func translateUser(raw []byte) ([]run.Event, error) {
	var m messageLine
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	var events []run.Event
	for _, b := range m.Message.Content {
		if b.Type == "tool_result" {
			events = append(events, run.ToolCompleted{ToolUseID: b.ToolUseID, IsError: b.IsError, Size: len(b.Content), Output: resultText(b.Content)})
		}
	}
	return events, nil
}

func translateDelta(raw []byte) ([]run.Event, error) {
	var d deltaLine
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	if d.Event.Type == "content_block_delta" && d.Event.Delta.Type == "text_delta" && d.Event.Delta.Text != "" {
		return []run.Event{run.Delta{Text: d.Event.Delta.Text}}, nil
	}
	return nil, nil
}

func translateResult(raw []byte) ([]run.Event, error) {
	var r resultLine
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	var events []run.Event
	if r.IsError && slices.ContainsFunc(authFailureMarkers, func(m string) bool { return strings.Contains(r.Result, m) }) {
		events = append(events, run.Status{Kind: run.StatusAuthFailed, Detail: r.Result})
	}
	if r.IsError && hitUsageLimit(r) {
		events = append(events, run.Status{Kind: run.StatusUsageLimit, Detail: r.Result, Raw: clipRaw(raw)})
	}
	for _, model := range slices.Sorted(maps.Keys(r.UsageSince)) {
		u := r.UsageSince[model]
		events = append(events, run.Usage{Model: model, Input: u.InputTokens, Output: u.OutputTokens, CacheRead: u.CacheReadInputTokens, CacheWrite: u.CacheCreationInputTokens, CostUSD: u.CostUSD})
	}
	return append(events, run.TurnCompleted{IsError: r.IsError, TerminalReason: r.TerminalReason, StopReason: r.StopReason, NumTurns: r.NumTurns, Result: r.Result}), nil
}

func hitUsageLimit(r resultLine) bool {
	return r.APIError == "usage_limit_reached" || r.APIError == "model_requires_usage_credits" ||
		(r.APIErrorStatus == 429 && strings.HasPrefix(r.Result, "You've hit your"))
}

func clipRaw(raw []byte) string {
	const most = 2048
	if len(raw) > most {
		raw = raw[:most]
	}
	return string(raw)
}

func translateRateLimit(raw []byte) ([]run.Event, error) {
	var r rateLimitLine
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	var utilization float64
	if r.Info.Utilization != nil {
		utilization = *r.Info.Utilization
	}
	status := run.Status{
		Kind: run.StatusRateLimited, Detail: fmt.Sprintf("%s %s %.2f", r.Info.Status, r.Info.Type, utilization),
		ResetsAt: resetTime(r.Info.ResetsAt), Window: r.Info.Type, Utilization: utilization, NoUtilization: r.Info.Utilization == nil,
	}
	if r.Info.Status == "allowed" {
		if r.Info.Type == "" {
			return nil, nil
		}
		status.Kind = run.StatusWindow
		return []run.Event{status}, nil
	}
	if r.Info.Status == "rejected" && r.Info.ErrorCode == "" && !modelScoped(r.Info.Type) {
		status.Kind, status.Raw = run.StatusUsageLimit, clipRaw(raw)
	}
	return []run.Event{status}, nil
}

func modelScoped(limit string) bool {
	return limit == "seven_day_opus" || limit == "seven_day_sonnet"
}

func resetTime(epochSeconds float64) time.Time {
	if epochSeconds <= 0 {
		return time.Time{}
	}
	return time.Unix(int64(epochSeconds), 0).UTC()
}

func resultText(content jsontext.Value) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var out []string
	for _, part := range parts {
		if part.Type == "text" {
			out = append(out, part.Text)
		}
	}
	return strings.Join(out, "\n")
}
