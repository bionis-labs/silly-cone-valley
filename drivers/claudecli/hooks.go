package claudecli

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const policyDeadline = 2 * time.Second

func guarded[T any](fn func() (T, error)) (value T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("controller panicked: %v", r)
		}
	}()
	return fn()
}

func (s *session) cancelRequest(id string) {
	if cancel, ok := s.requests.Load(id); ok {
		cancel.(context.CancelFunc)()
	}
}

func (s *session) serve(l line) {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	s.requests.Store(l.RequestID, context.CancelFunc(cancel))
	defer s.requests.Delete(l.RequestID)
	var in inbound
	_ = json.Unmarshal(l.Request, &in)
	var result any
	var err error
	switch in.Subtype {
	case "hook_callback":
		result, err = s.hook(ctx, l.Request)
	case "can_use_tool":
		result, err = s.approve(ctx, l.Request)
	default:
		err = fmt.Errorf("unsupported request %q", in.Subtype)
	}
	if err := s.ctl.answer(l.RequestID, result, err); err != nil {
		s.log.Debug("could not answer a control request", "subtype", in.Subtype, "error", err)
	}
}

func (s *session) hook(ctx context.Context, raw jsontext.Value) (any, error) {
	var req hookRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	switch req.CallbackID {
	case "policy":
		return s.preToolUse(ctx, req), nil
	}
	return nil, fmt.Errorf("unknown hook callback %q", req.CallbackID)
}

func (s *session) preToolUse(ctx context.Context, req hookRequest) any {
	ctx, cancel := context.WithTimeout(ctx, policyDeadline)
	defer cancel()
	type outcome struct {
		decision run.Decision
		err      error
	}
	answer := make(chan outcome, 1)
	go func() {
		d, err := guarded(func() (run.Decision, error) {
			return s.spec.Controller.Decide(ctx, run.ToolRequest{SessionID: s.spec.ID, ToolUseID: req.ToolUseID, Tool: req.Input.Tool, Input: req.Input.ToolIn})
		})
		answer <- outcome{d, err}
	}()
	select {
	case o := <-answer:
		return decisionAnswer(o.decision, o.err)
	case <-ctx.Done():
		return preToolAnswer(run.VerdictDeny, "policy unavailable: "+context.Cause(ctx).Error())
	}
}

func decisionAnswer(d run.Decision, err error) any {
	switch {
	case err != nil:
		return preToolAnswer(run.VerdictDeny, "policy unavailable: "+err.Error())
	case d.Verdict != run.VerdictAllow && d.Verdict != run.VerdictAsk && d.Verdict != run.VerdictDeny && d.Verdict != run.VerdictLeftToRuntime:
		return preToolAnswer(run.VerdictDeny, "policy returned an unknown verdict")
	}
	if d.Verdict == run.VerdictLeftToRuntime {
		return map[string]any{}
	}
	return preToolAnswer(d.Verdict, d.Reason)
}

func preToolAnswer(verdict run.Verdict, reason string) any {
	return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PreToolUse", "permissionDecision": string(verdict), "permissionDecisionReason": reason}}
}

func (s *session) approve(ctx context.Context, raw jsontext.Value) (any, error) {
	var req toolRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, err
	}
	approval, err := guarded(func() (run.Approval, error) {
		return s.spec.Controller.Approve(ctx, run.ToolRequest{SessionID: s.spec.ID, ToolUseID: req.ToolUseID, Tool: req.Tool, Input: req.Input, Rules: suggestedRules(req)})
	})
	switch {
	case err != nil:
		return map[string]any{"behavior": "deny", "message": "approval unavailable: " + err.Error()}, nil
	case !approval.Allow:
		return map[string]any{"behavior": "deny", "message": approval.Message}, nil
	}
	input := req.Input
	if len(approval.UpdatedInput) > 0 {
		input = approval.UpdatedInput
	}
	answer := map[string]any{"behavior": "allow", "updatedInput": input}
	if kept := keptPermissions(approval); len(kept) > 0 {
		answer["updatedPermissions"] = kept
	}
	return answer, nil
}
