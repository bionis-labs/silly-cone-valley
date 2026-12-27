package run

import (
	"context"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type BreakerObserver interface {
	RunBreakerTripped(run domain.RunID, trip domain.BreakerTrip)
}

type tripKey struct {
	breaker  domain.BreakerKind
	action   domain.BreakerAction
	enforced bool
}

func (a *actor) restoreWatch(ctx context.Context) {
	history, err := a.svc.wholeHistory(ctx, a.runID)
	if err != nil {
		a.svc.settings.Logger.Error("run: the circuit breakers could not read the run's history, they count from zero", "run", a.runID.String(), "error", err)
		blind := domain.BreakerTrip{Breaker: domain.BreakerBlind, Detail: "the circuit breakers could not read this run's history and count from zero"}
		a.save(a.run.BreakerTripped(blind, false, a.svc.env.Now()))
		return
	}
	for _, e := range history {
		if said, ok := e.(domain.RunMessage); ok && a.owner && said.Role == domain.RoleOwner {
			a.watch = a.watch.Fresh()
			continue
		}
		a.watch, _ = a.watch.Observe(e)
	}
}

func (a *actor) watched(e domain.Event, policy Decision) Decision {
	decision := a.judged(e, policy)
	switch e := e.(type) {
	case domain.ToolRequested:
		if _, done := a.completed[e.ToolUseID]; done {
			delete(a.completed, e.ToolUseID)
			return decision
		}
		if a.ending == notEnding && decision.Verdict != VerdictDeny && strings.HasPrefix(e.Tool, domain.GatewayToolPrefix) {
			a.unanswered[e.ToolUseID] = struct{}{}
		}
	case domain.ToolCompleted:
		if _, asked := a.unanswered[e.ToolUseID]; !asked {
			a.completed[e.ToolUseID] = struct{}{}
		}
		delete(a.unanswered, e.ToolUseID)
		if a.ending != notEnding && len(a.unanswered) == 0 {
			a.allAnswered()
		}
	}
	return decision
}

func (a *actor) allAnswered() {
	select {
	case <-a.answered:
	default:
		close(a.answered)
	}
}

func (a *actor) judged(e domain.Event, policy Decision) Decision {
	next, trip := a.watch.Observe(e)
	a.watch = next
	if a.halted != "" && policy.Verdict != VerdictDeny {
		if _, asked := e.(domain.ToolRequested); asked {
			return Decision{Verdict: VerdictDeny, Reason: a.halted}
		}
	}
	if !trip.Tripped() {
		return policy
	}
	enforced := !a.svc.settings.Live().NoBreakers
	if a.ending == notEnding && a.firstTrip(trip, enforced) {
		a.trip(trip, enforced)
	}
	if !enforced || policy.Verdict == VerdictDeny {
		return policy
	}
	return Decision{Verdict: VerdictDeny, Reason: trip.RefusalText()}
}

func (a *actor) firstTrip(trip domain.BreakerTrip, enforced bool) bool {
	if trip.Action == domain.BreakerSteer {
		return true
	}
	key := tripKey{trip.Breaker, trip.Action, enforced}
	if _, done := a.tripped[key]; done {
		return false
	}
	a.tripped[key] = struct{}{}
	return true
}

func (a *actor) trip(trip domain.BreakerTrip, enforced bool) {
	a.save(a.run.BreakerTripped(trip, enforced, a.svc.env.Now()))
	a.svc.settings.Logger.Warn("run: a circuit breaker tripped", "run", a.runID.String(), "breaker", string(trip.Breaker), "action", string(trip.Action), "tool", trip.Tool, "count", trip.Count, "enforced", enforced)
	if !enforced || trip.Action == domain.BreakerSteer {
		return
	}
	a.halted = trip.StopReason() + ". No call runs in this run until the owner writes to it."
	if observer, ok := a.svc.observer.(BreakerObserver); ok {
		observer.RunBreakerTripped(a.runID, trip)
	}
	a.haltForBreaker()
}

func (a *actor) newIntent() {
	if !a.owner {
		return
	}
	a.watch = a.watch.Fresh()
	a.halted = ""
	clear(a.tripped)
}

func (a *actor) haltForBreaker() {
	if !a.owner {
		a.beginEnd(endingByOwner)
		return
	}
	if a.interrupting || a.run.State() != domain.RunStateLive {
		return
	}
	a.beginInterrupt(a.svc.ctx, make(chan interruptReply, 1))
}
