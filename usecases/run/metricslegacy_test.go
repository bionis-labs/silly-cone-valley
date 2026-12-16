package run_test

import (
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type legacyTally struct {
	activeSince map[domain.RunID]time.Time
	lastSeen    map[domain.RunID]time.Time
	openedAt    map[domain.ApprovalID]time.Time
	metrics     domain.InboxMetrics
	decisions   []time.Duration
}

func legacyMeasureInbox(events []domain.Event, now time.Time) domain.InboxMetrics {
	t := legacyTally{activeSince: map[domain.RunID]time.Time{}, lastSeen: map[domain.RunID]time.Time{}, openedAt: map[domain.ApprovalID]time.Time{}}
	for _, e := range events {
		t.take(e)
	}
	for _, since := range t.activeSince {
		t.metrics.ActiveTime += now.Sub(since)
	}
	t.metrics.Decided = len(t.decisions)
	t.metrics.MedianDecision = legacyMedian(t.decisions)
	return t.metrics
}

func (t *legacyTally) take(e domain.Event) {
	if id, ok := domain.RunOf(e); ok {
		defer func() { t.lastSeen[id] = e.OccurredAt() }()
	}
	switch ev := e.(type) {
	case domain.RunStarted:
		t.activeSince[ev.RunID] = ev.At
	case domain.RunResumed:
		t.activeSince[ev.RunID] = ev.At
	case domain.RunHibernated:
		t.pause(ev.RunID, ev.At)
	case domain.RunInterrupted:
		end := ev.At
		if seen, ok := t.lastSeen[ev.RunID]; ok && ev.Reason == domain.InterruptEngineRestart {
			end = seen
		}
		t.pause(ev.RunID, end)
	case domain.RunEnded:
		t.pause(ev.RunID, ev.At)
	case domain.ApprovalOpened:
		t.metrics.Opened++
		t.openedAt[ev.ApprovalID] = ev.At
	case domain.ApprovalDecided:
		if opened, ok := t.openedAt[ev.ApprovalID]; ok {
			t.decisions = append(t.decisions, ev.At.Sub(opened))
		}
	}
}

func (t *legacyTally) pause(id domain.RunID, at time.Time) {
	if since, ok := t.activeSince[id]; ok {
		t.metrics.ActiveTime += at.Sub(since)
		delete(t.activeSince, id)
	}
}

func legacyMedian(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Sorted(slices.Values(values))
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return (sorted[middle-1] + sorted[middle]) / 2
}
