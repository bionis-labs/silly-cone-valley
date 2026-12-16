package codexcli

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
	case <-t.started:
	case <-time.After(s.initWait):
		return s.escalate(), nil
	case <-s.proc.done:
		return run.InterruptResult{}, run.ErrSessionClosed
	case <-ctx.Done():
		return run.InterruptResult{}, context.Cause(ctx)
	}
	s.mu.Lock()
	s.queue = nil
	id := t.id
	s.mu.Unlock()
	if _, err := s.rpc.request(ctx, "turn/interrupt", map[string]any{"threadId": s.thread, "turnId": id}, interruptAck); err != nil {
		if ctx.Err() != nil {
			return run.InterruptResult{}, context.Cause(ctx)
		}
		return s.escalate(), nil
	}
	select {
	case <-t.done:
		return run.InterruptResult{Cancelled: true}, nil
	case <-time.After(s.cancelFor):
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
	s.serving.Wait()
	if s.proc.exited() {
		return s.proc.exit
	}
	return run.ExitInfo{Code: -1}
}
