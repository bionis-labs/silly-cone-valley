package run

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type interruptReply struct {
	view InterruptView
	err  error
}

func (s *Service) Interrupt(ctx context.Context, runID string) (InterruptView, error) {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return InterruptView{}, err
	}
	a, err := s.actorOf(ctx, id)
	if err != nil {
		return InterruptView{}, err
	}
	reply := make(chan interruptReply, 1)
	a.mail.post(func(a *actor) bool { return a.beginInterrupt(ctx, reply) })
	select {
	case r := <-reply:
		return r.view, r.err
	case <-a.done:
		return InterruptView{Escalated: true}, nil
	case <-ctx.Done():
		return InterruptView{}, context.Cause(ctx)
	}
}

func (a *actor) beginInterrupt(ctx context.Context, reply chan<- interruptReply) bool {
	if a.ending != notEnding {
		reply <- interruptReply{err: fmt.Errorf("%w: the run is ending", domain.ErrConflict)}
		return false
	}
	if a.interrupting {
		reply <- interruptReply{err: fmt.Errorf("%w: an interrupt is already running", domain.ErrConflict)}
		return false
	}
	if _, _, err := a.run.TurnInterrupted(false, a.svc.env.Now()); err != nil {
		reply <- interruptReply{err: err}
		return false
	}
	a.interrupting = true
	a.svc.wg.Go(func() {
		result, err := a.session.Interrupt(ctx)
		a.mail.post(func(a *actor) bool { return a.interrupted(result, err, reply) })
	})
	return false
}

func (a *actor) interrupted(result InterruptResult, err error, reply chan<- interruptReply) bool {
	a.interrupting = result.Escalated
	if err != nil {
		reply <- interruptReply{err: err}
		return false
	}
	if result.Cancelled || result.Escalated {
		_ = a.do(a.run.TurnInterrupted(result.Escalated, a.svc.env.Now()))
	}
	reply <- interruptReply{view: InterruptView{Cancelled: result.Cancelled, Escalated: result.Escalated}}
	return false
}
