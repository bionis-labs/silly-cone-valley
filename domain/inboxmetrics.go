package domain

import (
	"slices"
	"time"
)

const minimumActiveTime = 10 * time.Minute

type InboxMetrics struct {
	Opened         int
	Decided        int
	ActiveTime     time.Duration
	MedianDecision time.Duration
}

func (m InboxMetrics) CardsPerAgentHour() (float64, bool) {
	if m.ActiveTime < minimumActiveTime {
		return 0, false
	}
	return float64(m.Opened) / m.ActiveTime.Hours(), true
}

func (m InboxMetrics) HasDecisions() bool { return m.Decided > 0 }

type InboxTally struct {
	activeSince time.Time
	active      bool
	lastSeen    time.Time
	seen        bool
	openedAt    map[ApprovalID]time.Time
	opened      int
	activeTime  time.Duration
	decisions   []time.Duration
}

func NewInboxTally() *InboxTally {
	return &InboxTally{openedAt: map[ApprovalID]time.Time{}}
}

func MeasureInbox(events []Event, now time.Time) InboxMetrics {
	tallies := map[RunID]*InboxTally{}
	var measured InboxMetrics
	var decisions []time.Duration
	for _, e := range events {
		id, ok := RunOf(e)
		if !ok {
			continue
		}
		if tallies[id] == nil {
			tallies[id] = NewInboxTally()
		}
		tallies[id].Take(e)
	}
	for _, t := range tallies {
		measured.Opened += t.Opened()
		measured.ActiveTime += t.ActiveTime()
		if since, active := t.ActiveSince(); active {
			measured.ActiveTime += now.Sub(since)
		}
		decisions = append(decisions, t.Decisions()...)
	}
	measured.Decided = len(decisions)
	measured.MedianDecision = MedianDuration(slices.Sorted(slices.Values(decisions)))
	return measured
}

func (t *InboxTally) Opened() int { return t.opened }

func (t *InboxTally) ActiveTime() time.Duration { return t.activeTime }

func (t *InboxTally) ActiveSince() (time.Time, bool) { return t.activeSince, t.active }

func (t *InboxTally) Decisions() []time.Duration { return t.decisions }

func (t *InboxTally) Take(e Event) {
	switch ev := e.(type) {
	case RunStarted:
		t.activeSince, t.active = ev.At, true
	case RunResumed:
		t.activeSince, t.active = ev.At, true
	case RunHibernated:
		t.pause(ev.At)
	case RunInterrupted:
		t.pause(t.endOfActivity(ev))
	case RunEnded:
		t.pause(ev.At)
	case ApprovalOpened:
		t.opened++
		t.openedAt[ev.ApprovalID] = ev.At
	case ApprovalDecided:
		if opened, ok := t.openedAt[ev.ApprovalID]; ok {
			t.decisions = append(t.decisions, ev.At.Sub(opened))
		}
	}
	t.lastSeen, t.seen = e.OccurredAt(), true
}

func (t *InboxTally) endOfActivity(ev RunInterrupted) time.Time {
	if t.seen && ev.Reason == InterruptEngineRestart {
		return t.lastSeen
	}
	return ev.At
}

func (t *InboxTally) pause(at time.Time) {
	if t.active {
		t.activeTime += at.Sub(t.activeSince)
		t.active = false
	}
}

func MedianDuration(sorted []time.Duration) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}
