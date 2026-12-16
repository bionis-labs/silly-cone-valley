package antigravitycli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type permissionParams struct {
	ToolCall update `json:"toolCall"`
	Options  []struct {
		ID   string `json:"optionId"`
		Kind string `json:"kind"`
	} `json:"options"`
}

func (s *session) serve(m message) {
	if m.Method != "session/request_permission" {
		_ = s.rpc.refuse(m.ID, "this client does not handle "+m.Method)
		return
	}
	var p permissionParams
	_ = json.Unmarshal(m.Params, &p)
	t := p.ToolCall.tool()
	name, input := t.request()
	allowed := s.authorize(t.ID, name, input)
	_ = s.rpc.respond(m.ID, outcomeOf(p, allowed))
}

func outcomeOf(p permissionParams, allowed bool) map[string]any {
	want := "reject_once"
	if allowed {
		want = "allow_once"
	}
	for _, option := range p.Options {
		if option.Kind == want {
			return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option.ID}}
		}
	}
	return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
}

func (s *session) authorize(id, tool string, input jsontext.Value) bool {
	s.mu.Lock()
	s.decided[id] = true
	s.mu.Unlock()
	request := run.ToolRequest{SessionID: s.spec.ID, ToolUseID: id, Tool: tool, Input: input}
	ctx, cancel := context.WithTimeout(s.ctx, policyDeadline)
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
