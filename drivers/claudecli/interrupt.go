package claudecli

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (s *session) Interrupt(ctx context.Context) (run.InterruptResult, error) {
	t := s.currentTurn()
	if t == nil {
		return run.InterruptResult{}, nil
	}
	select {
	case <-t.done:
		return run.InterruptResult{}, nil
	default:
	}
	select {
	case <-t.done:
		return run.InterruptResult{}, nil
	case <-t.init:
	case <-time.After(s.initWait):
		return s.escalate(), nil
	case <-s.proc.done:
		return run.InterruptResult{}, run.ErrSessionClosed
	case <-ctx.Done():
		return run.InterruptResult{}, context.Cause(ctx)
	}
	if _, err := s.ctl.request(ctx, map[string]any{"subtype": "interrupt"}, interruptAck); err != nil {
		if ctx.Err() != nil {
			return run.InterruptResult{}, context.Cause(ctx)
		}
		return s.escalate(), nil
	}
	return s.awaitCancel(ctx, t)
}

func (s *session) awaitCancel(ctx context.Context, t *turn) (run.InterruptResult, error) {
	select {
	case <-t.done:
		return run.InterruptResult{Cancelled: true}, nil
	case <-time.After(s.cancelDeadline):
		return s.escalate(), nil
	case <-s.proc.done:
		return run.InterruptResult{}, run.ErrSessionClosed
	case <-ctx.Done():
		return run.InterruptResult{}, context.Cause(ctx)
	}
}

func (s *session) escalate() run.InterruptResult {
	s.proc.closeStdin()
	if !s.waitProc(escalateGrace) {
		s.proc.kill()
	}
	return run.InterruptResult{Escalated: true}
}

func (s *session) waitProc(d time.Duration) bool {
	select {
	case <-s.proc.done:
		return true
	case <-time.After(d):
		return false
	}
}

func (s *session) Stop(ctx context.Context, grace time.Duration) (run.ExitInfo, error) {
	s.stopOnce.Do(func() { s.stopInfo = s.stop(context.WithoutCancel(ctx), grace) })
	return s.stopInfo, nil
}

func (s *session) stop(ctx context.Context, grace time.Duration) run.ExitInfo {
	if s.currentTurn() != nil && !s.proc.exited() {
		interruptCtx, cancel := context.WithTimeout(ctx, grace)
		_, _ = s.Interrupt(interruptCtx)
		cancel()
	}
	s.cancel(run.ErrSessionClosed)
	s.proc.closeStdin()
	s.waitProc(grace)
	if !s.proc.exited() {
		s.proc.kill()
	}
	close(s.abandon)
	s.waitProc(killWait)
	s.waitServing(killWait)
	info := run.ExitInfo{Code: -1}
	if s.proc.exited() {
		info = s.proc.exit
	}
	if !s.spec.InPlace && !s.claims.busy(s.spec.Dir, s.claim) {
		info.Swept = sweepDir(ctx, s.spec.Dir, s.sweepGrace, onlyForSession(s.spec))
	}
	return info
}

func (s *session) waitServing(d time.Duration) {
	done := make(chan struct{})
	go func() {
		s.serving.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}
