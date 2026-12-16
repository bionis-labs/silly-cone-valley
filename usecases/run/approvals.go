package run

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type DecideInput struct {
	Decision string
	Note     string
	Keep     string
}

type approvalResult struct {
	allow   bool
	message string
	keep    domain.ApprovalKeep
	rules   []string
}

type cardReply struct {
	waiter <-chan approvalResult
	err    error
}

func (a *actor) openCard(ctx context.Context, req domain.ApprovalRequest) (<-chan approvalResult, error) {
	reply := make(chan cardReply, 1)
	open := func(a *actor) {
		if err := context.Cause(ctx); err != nil {
			reply <- cardReply{err: err}
			return
		}
		next, events, err := a.run.OpenApproval(req, a.svc.env.Now())
		if err != nil {
			a.svc.settings.Logger.Warn("run: a request could not be opened", "run", a.run.ID().String(), "state", string(a.run.State()), "error", err)
			reply <- cardReply{err: err}
			return
		}
		waiter := make(chan approvalResult, 1)
		a.waiters[req.ID] = waiter
		if err := a.do(next, events, nil); err != nil {
			delete(a.waiters, req.ID)
			reply <- cardReply{err: err}
			return
		}
		reply <- cardReply{waiter: waiter}
	}
	a.mail.post(func(a *actor) bool {
		if state := a.run.State(); state == domain.RunStateStarting || state == domain.RunStateResuming {
			a.parked = append(a.parked, open)
			return false
		}
		open(a)
		return false
	})
	select {
	case r := <-reply:
		return r.waiter, r.err
	case <-a.done:
		return nil, ErrSessionClosed
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

func (a *actor) openParked() {
	parked := a.parked
	a.parked = nil
	for _, open := range parked {
		open(a)
	}
}

func (a *actor) decide(id domain.ApprovalID, in decision, reply chan<- error) bool {
	next, events, err := a.run.DecideKeeping(id, in.decision, in.keep, in.note, a.svc.env.Now())
	if errors.Is(err, domain.ErrConflict) {
		err = conflictOf(ErrApprovalClosed, "approval %s is already closed", id)
	}
	reply <- a.do(next, events, err)
	return false
}

func (a *actor) closeCard(id domain.ApprovalID, reason domain.CloseReason) {
	a.mail.post(func(a *actor) bool {
		_ = a.do(a.run.ExpireApproval(id, reason, a.svc.env.Now()))
		return false
	})
}

func (a *actor) cancelCard(id domain.ApprovalID, cause error) {
	a.mail.post(func(a *actor) bool {
		_ = a.do(a.run.ExpireApproval(id, a.reasonFor(cause), a.svc.env.Now()))
		return false
	})
}

func (a *actor) reasonFor(cause error) domain.CloseReason {
	switch {
	case !errors.Is(cause, ErrSessionClosed):
		return domain.CloseTurnEnded
	case a.ending == endingByOwner:
		return domain.CloseStopped
	}
	return domain.CloseProcessExited
}

func (a *actor) settle(events []domain.Event) {
	for _, e := range events {
		switch e := e.(type) {
		case domain.ApprovalOpened:
			a.svc.index(e.ApprovalID, a)
		case domain.ApprovalDecided:
			a.resolve(e.ApprovalID, approvalResult{allow: e.Decision == domain.ApprovalAllowed, message: cmp.Or(e.Note, "denied by the owner"), keep: e.Keep, rules: e.Rules})
		case domain.ApprovalExpired:
			a.resolve(e.ApprovalID, approvalResult{message: "the request closed: " + string(e.Reason)})
		}
	}
}

func (a *actor) resolve(id domain.ApprovalID, result approvalResult) {
	a.svc.unindex(id)
	if waiter, ok := a.waiters[id]; ok {
		delete(a.waiters, id)
		waiter <- result
	}
}

func (c *controller) Approve(ctx context.Context, req ToolRequest) (Approval, error) {
	decision := c.judge(ctx, req)
	switch decision.Verdict {
	case domain.VerdictAllow:
		return Approval{Allow: true, UpdatedInput: req.Input}, nil
	case domain.VerdictDeny:
		return Approval{Message: decision.Reason}, nil
	case domain.VerdictLeftToRuntime:
		if slices.Contains(c.actor.gateway, req.Tool) {
			return Approval{Allow: true, UpdatedInput: req.Input}, nil
		}
		decision = domain.RegularAsk(req.Tool)
	}
	id, err := domain.ParseApprovalID(c.actor.svc.env.NewID())
	if err != nil {
		return Approval{Message: err.Error()}, nil
	}
	waiter, err := c.actor.openCard(ctx, domain.ApprovalRequest{ID: id, ToolUseID: req.ToolUseID, Tool: req.Tool, Input: req.Input, Tier: decision.Tier, Cause: decision.Cause, Rules: req.Rules, Keeps: c.actor.keeps()})
	if err != nil {
		return Approval{Message: "the request could not be opened: " + err.Error()}, nil
	}
	return c.await(ctx, id, waiter, req.Input), nil
}

func (c *controller) await(ctx context.Context, id domain.ApprovalID, waiter <-chan approvalResult, input []byte) Approval {
	select {
	case result := <-waiter:
		return answerOf(result, input)
	case <-ctx.Done():
		c.actor.cancelCard(id, context.Cause(ctx))
		c.afterClose(waiter)
		return Approval{Message: "the request was cancelled"}
	case <-c.actor.svc.env.After(domain.ApprovalLifetime):
		c.actor.closeCard(id, domain.CloseExpired)
		return answerOf(c.afterClose(waiter), input)
	}
}

func (c *controller) afterClose(waiter <-chan approvalResult) approvalResult {
	select {
	case result := <-waiter:
		return result
	case <-c.actor.done:
		return approvalResult{message: "the run ended"}
	}
}

func (a *actor) keeps() []domain.ApprovalKeep {
	var keeps []domain.ApprovalKeep
	if a.forTask {
		keeps = append(keeps, domain.KeepTask)
	}
	if domain.IsEngineWorktree(a.workspace) {
		keeps = append(keeps, domain.KeepAlways)
	}
	return keeps
}

func answerOf(result approvalResult, input []byte) Approval {
	if !result.allow {
		return Approval{Message: result.message}
	}
	return Approval{Allow: true, UpdatedInput: input, Keep: result.keep, Rules: result.rules}
}

func (s *Service) Decide(ctx context.Context, approvalID string, in DecideInput) error {
	id, err := domain.ParseApprovalID(approvalID)
	if err != nil {
		return err
	}
	choice, err := domain.ParseApprovalDecision(in.Decision)
	if err != nil {
		return err
	}
	keep, err := domain.ParseApprovalKeep(in.Keep)
	if err != nil {
		return err
	}
	return s.decideOne(ctx, id, decision{decision: choice, keep: keep, note: in.Note})
}

type decision struct {
	decision domain.ApprovalDecision
	keep     domain.ApprovalKeep
	note     string
}

func (s *Service) decideOne(ctx context.Context, id domain.ApprovalID, in decision) error {
	a := s.approvalOwner(id)
	if a == nil {
		return s.unknownApproval(ctx, id)
	}
	reply := make(chan error, 1)
	a.mail.post(func(a *actor) bool { return a.decide(id, in, reply) })
	select {
	case err := <-reply:
		return err
	case <-a.done:
		return conflictOf(ErrApprovalClosed, "approval %s closed with its run", id)
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (s *Service) unknownApproval(ctx context.Context, id domain.ApprovalID) error {
	if _, err := s.repo.RunOfApproval(ctx, id); err != nil {
		return err
	}
	return conflictOf(ErrApprovalClosed, "approval %s is already closed", id)
}

func (s *Service) approvalOwner(id domain.ApprovalID) *actor {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.approvals[id]
}

func (s *Service) index(id domain.ApprovalID, a *actor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.approvals[id] = a
}

func (s *Service) unindex(id domain.ApprovalID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.approvals, id)
}
