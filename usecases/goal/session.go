package goal

import (
	"fmt"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const maxRejects = 3

type session struct {
	goal     domain.GoalID
	inPlace  bool
	mu       sync.Mutex
	rejects  int
	last     string
	accepted bool
	sealed   bool
	stopped  bool
	authLost bool
	breaker  string
	decided  chan struct{}
	ended    chan struct{}
	decide   sync.Once
	end      sync.Once
}

func newSession(goal domain.GoalID) *session {
	return &session{goal: goal, decided: make(chan struct{}), ended: make(chan struct{})}
}

func (h *session) markDecided() { h.decide.Do(func() { close(h.decided) }) }

func (h *session) markEnded() { h.end.Do(func() { close(h.ended) }) }

func (h *session) markProcessStopped() {
	h.mu.Lock()
	h.stopped = true
	h.mu.Unlock()
	h.markEnded()
}

func (h *session) markAuthLost() {
	h.mu.Lock()
	h.authLost = true
	h.mu.Unlock()
	h.markEnded()
}

func (h *session) markBreaker(reason string) {
	h.mu.Lock()
	h.breaker = reason
	h.mu.Unlock()
}

func (h *session) refuseMore() error {
	switch {
	case h.accepted:
		return fmt.Errorf("%w: this run already handed in a plan or an answer, there is no second one", domain.ErrConflict)
	case h.sealed:
		return fmt.Errorf("%w: this planning run is closed", domain.ErrConflict)
	case h.rejects >= maxRejects:
		return fmt.Errorf("%w: no tries left, this run is stopped", domain.ErrConflict)
	}
	return nil
}

func (h *session) reject(err error) error {
	h.rejects++
	h.last = domain.OneLine(err.Error())
	if h.rejects >= maxRejects {
		h.markDecided()
		return fmt.Errorf("%w\nThis was your last try (no tries left): the run is stopped.", err)
	}
	return fmt.Errorf("%w\nYou have %d tries left.", err, maxRejects-h.rejects)
}

func (h *session) accept() {
	h.accepted = true
	h.markDecided()
}

type outcome struct {
	accepted bool
	rejects  int
	last     string
	stopped  bool
	authLost bool
	breaker  string
}

func (h *session) seal() outcome {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sealed = true
	return outcome{accepted: h.accepted, rejects: h.rejects, last: h.last, stopped: h.stopped, authLost: h.authLost, breaker: h.breaker}
}

func (o outcome) problem() string {
	switch {
	case o.authLost:
		return "Claude Code needs a new login, so the host could not run"
	case o.breaker != "":
		return "the host run was stopped by a circuit breaker: " + o.breaker
	case o.rejects > 0 && o.stopped:
		return "the host process stopped before it proposed a valid plan, its last plan was refused: " + o.last
	case o.rejects > 0:
		return "the host could not produce a valid plan: " + o.last
	case o.stopped:
		return "the host process stopped before it proposed a plan"
	}
	return "the host ended its turn without proposing a plan"
}
