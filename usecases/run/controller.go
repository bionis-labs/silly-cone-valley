package run

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type controller struct {
	actor *actor
}

func (c *controller) Decide(ctx context.Context, req ToolRequest) (Decision, error) {
	decision := c.judge(ctx, req)
	policy := Decision{Verdict: Verdict(decision.Verdict), Reason: decision.Reason}
	if err := ctx.Err(); err != nil {
		return Decision{}, context.Cause(ctx)
	}
	answer := make(chan Decision, 1)
	c.actor.mail.post(func(a *actor) bool {
		requested := a.run.ToolWasRequested(req.ToolUseID, req.Tool, req.Input, decision, a.svc.env.Now())
		a.save(requested)
		answer <- a.watched(requested, policy)
		return false
	})
	select {
	case final := <-answer:
		return final, nil
	case <-c.actor.done:
		return Decision{}, ErrSessionClosed
	case <-ctx.Done():
		return Decision{}, context.Cause(ctx)
	}
}

func (c *controller) judge(ctx context.Context, req ToolRequest) domain.PolicyDecision {
	a := c.actor
	if !a.regular {
		return domain.Decide(req.Tool)
	}
	if !domain.JudgedInRegular(req.Tool) {
		return domain.LeftToRuntime()
	}
	call, err := domain.ParseToolCall(req.Tool, req.Input)
	if err != nil {
		return domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: "the tool input is not what the tool takes: " + err.Error()}
	}
	settings := a.svc.settings
	paths := make([]domain.ResolvedPath, 0, len(call.Paths()))
	for _, raw := range call.Paths() {
		expanded, err := domain.ExpandPath(raw, settings.Home)
		if err != nil {
			return domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: "a path cannot be trusted: " + err.Error()}
		}
		resolved, err := a.svc.workspaces.Resolve(ctx, a.workspace, expanded)
		if err != nil {
			return domain.PolicyDecision{Verdict: domain.VerdictDeny, Tier: domain.TierT4, Reason: "a path could not be resolved: " + err.Error()}
		}
		paths = append(paths, domain.ResolvedPath{Requested: domain.LexicalPath(expanded, a.workspace), Resolved: resolved})
	}
	return domain.DecideRegular(call, paths, domain.Scope{Workspace: a.workspace, EngineRoot: settings.EngineRoot, Gateway: a.gateway})
}
