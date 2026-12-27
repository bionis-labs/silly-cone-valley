package codexcli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type approvalParams struct {
	ItemID      string         `json:"itemId"`
	Command     string         `json:"command"`
	Permissions jsontext.Value `json:"permissions"`
	ServerName  string         `json:"serverName"`
	Meta        struct {
		Kind       string         `json:"codex_approval_kind"`
		ToolName   string         `json:"tool_name"`
		ToolParams jsontext.Value `json:"tool_params"`
	} `json:"_meta"`
}

func (s *session) serve(m message) {
	var p approvalParams
	_ = json.Unmarshal(m.Params, &p)
	switch m.Method {
	case "item/commandExecution/requestApproval":
		tool, input := commandRequest(p.Command)
		s.answerWith(m, s.authorize(p.ItemID, tool, input), map[string]any{"decision": "accept"}, map[string]any{"decision": "decline"})
	case "item/fileChange/requestApproval":
		s.mu.Lock()
		known := s.items[p.ItemID]
		s.mu.Unlock()
		tool, input := known.request()
		if known.Type != "fileChange" {
			tool, input = pathRequest("")
		}
		s.answerWith(m, s.authorize(p.ItemID, tool, input), map[string]any{"decision": "accept"}, map[string]any{"decision": "decline"})
	case "item/permissions/requestApproval":
		allowed := s.authorize(p.ItemID, "Permissions", m.Params)
		s.answerWith(m, allowed, map[string]any{"permissions": p.Permissions, "scope": "turn"}, map[string]any{"permissions": map[string]any{}, "scope": "turn"})
	case "mcpServer/elicitation/request":
		if p.Meta.Kind != "mcp_tool_call" {
			_ = s.rpc.respond(m.ID, map[string]any{"action": "decline"})
			return
		}
		input := []byte(p.Meta.ToolParams)
		if len(input) == 0 {
			input = []byte("{}")
		}
		id, tool := string(m.ID), "mcp__"+p.ServerName+"__"+p.Meta.ToolName
		s.mu.Lock()
		s.asked[tool] = append(s.asked[tool], id)
		s.mu.Unlock()
		s.answerWith(m, s.authorize(id, tool, input), map[string]any{"action": "accept", "content": map[string]any{}}, map[string]any{"action": "decline"})
	default:
		_ = s.rpc.refuse(m.ID, "this client does not handle "+m.Method)
	}
}

func (s *session) answerWith(m message, allowed bool, yes, no map[string]any) {
	answer := no
	if allowed {
		answer = yes
	}
	if err := s.rpc.respond(m.ID, answer); err != nil {
		s.log.Debug("could not answer a request", "method", m.Method, "error", err)
	}
}

func (s *session) authorize(id, tool string, input []byte) bool {
	s.mu.Lock()
	s.decided[id] = true
	s.mu.Unlock()
	request := run.ToolRequest{SessionID: s.spec.ID, ToolUseID: id, Tool: tool, Input: input}
	ctx, cancel := context.WithTimeout(s.ctx, run.PolicyWait)
	decision, err := guarded(func() (run.Decision, error) { return s.spec.Controller.Decide(ctx, request) })
	cancel()
	switch {
	case err != nil:
		return false
	case decision.Verdict == run.VerdictAllow:
		return true
	case decision.Verdict == run.VerdictDeny:
		return false
	}
	approval, err := guarded(func() (run.Approval, error) { return s.spec.Controller.Approve(s.ctx, request) })
	return err == nil && approval.Allow
}
