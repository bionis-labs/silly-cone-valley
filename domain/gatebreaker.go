package domain

import (
	"slices"
	"time"
)

const BreakerGateFailures BreakerKind = "gate_failures"

const GateFailuresAfter = 3

func GateFailuresFreezeReason() string {
	return numberWord(GateFailuresAfter) + " gate failures in a row"
}

type TaskBreakerTripped struct {
	TaskScope
	Breaker  BreakerKind
	Action   BreakerAction
	Count    int
	Detail   string
	Enforced bool
	At       time.Time
}

func (TaskBreakerTripped) EventName() string { return "task.breaker_tripped" }

func (e TaskBreakerTripped) OccurredAt() time.Time { return e.At }

type GateWatch struct {
	profile  GateProfile
	failed   []string
	logged   bool
	enforced bool
}

func WatchGates(profile GateProfile, history []Event) GateWatch {
	w := GateWatch{profile: profile}
	for _, e := range history {
		w = w.Observe(e)
	}
	return w
}

func (w GateWatch) Observe(e Event) GateWatch {
	switch e := e.(type) {
	case ReceiptRecorded:
		return w.receipt(e)
	case TaskBreakerTripped:
		if e.Breaker == BreakerGateFailures {
			w.logged, w.enforced = w.logged || !e.Enforced, w.enforced || e.Enforced
		}
	case TaskVerified, TaskUnfrozen:
		return w.reset()
	}
	return w
}

func (w GateWatch) receipt(e ReceiptRecorded) GateWatch {
	switch {
	case w.profile.isReview(e.Gate):
		return w.reset()
	case e.Verdict != VerdictFail, slices.Contains(w.failed, e.Commit):
		return w
	}
	w.failed = append(slices.Clone(w.failed), e.Commit)
	return w
}

func (w GateWatch) reset() GateWatch {
	w.failed, w.logged, w.enforced = nil, false, false
	return w
}

func (w GateWatch) Failures() int { return len(w.failed) }

func (w GateWatch) Trip(submitted string, enforced bool) BreakerTrip {
	if w.done(enforced) || len(w.failed) < GateFailuresAfter || w.failed[len(w.failed)-1] != submitted {
		return BreakerTrip{}
	}
	return BreakerTrip{Breaker: BreakerGateFailures, Action: BreakerFreeze, Count: len(w.failed), Detail: GateFailuresFreezeReason()}
}

func (w GateWatch) done(enforced bool) bool {
	if enforced {
		return w.enforced
	}
	return w.logged || w.enforced
}

func (t Task) TripBreaker(trip BreakerTrip, enforced bool, at time.Time) (Task, []Event, error) {
	if err := t.require("be stopped by a circuit breaker", TaskStateVerifying); err != nil {
		return t, nil, err
	}
	tripped := TaskBreakerTripped{TaskScope: TaskScope{TaskID: t.id}, Breaker: trip.Breaker, Action: trip.Action, Count: trip.Count, Detail: trip.Detail, Enforced: enforced, At: at}
	if !enforced || trip.Action != BreakerFreeze {
		return t, []Event{tripped}, nil
	}
	frozen, events, err := t.Freeze(trip.Detail, at)
	if err != nil {
		return t, nil, err
	}
	return frozen, append([]Event{tripped}, events...), nil
}

func (p GateProfile) isReview(gate string) bool {
	return slices.ContainsFunc(p.gates, func(g Gate) bool { return g.kind == GateReview && g.id.text == gate })
}
