package domain

import (
	"maps"
	"slices"
	"time"
)

type SnoozeChoice string

const (
	SnoozeHour      SnoozeChoice = "hour"
	SnoozeFourHours SnoozeChoice = "four_hours"
	SnoozeTomorrow  SnoozeChoice = "tomorrow"
)

const noStandupMinutes = 9 * 60

func ParseSnoozeChoice(raw string) (SnoozeChoice, error) {
	switch choice := SnoozeChoice(raw); choice {
	case SnoozeHour, SnoozeFourHours, SnoozeTomorrow:
		return choice, nil
	}
	return "", invalid("choice", "is not hour, four_hours or tomorrow")
}

func SnoozeUntil(now time.Time, choice SnoozeChoice, slot StandupSlot, loc *time.Location) time.Time {
	switch choice {
	case SnoozeHour:
		return now.Add(time.Hour)
	case SnoozeFourHours:
		return now.Add(4 * time.Hour)
	}
	at := TimeOfDay{noStandupMinutes}
	if slot.On() {
		at = slot.At()
	}
	tomorrow := instantOf(dayOf(now.In(loc)).next(), at, loc)
	if soonest := now.Add(time.Hour); tomorrow.Before(soonest) {
		return soonest
	}
	return tomorrow
}

const snoozeExpiryMargin = time.Hour

func SnoozeBeforeExpiry(until, expires, now time.Time) (time.Time, bool) {
	if expires.IsZero() {
		return until, true
	}
	latest := expires.Add(-snoozeExpiryMargin)
	if !latest.After(now) {
		return time.Time{}, false
	}
	if until.After(latest) {
		return latest, true
	}
	return until, true
}

func Snoozable(kind NeedKind) bool {
	switch kind {
	case NeedApproval, NeedAsk, NeedPlan, NeedShip, NeedTask, NeedRoom, NeedHire, NeedSuggestion, NeedNote:
		return true
	}
	return false
}

type Snoozes struct{ until map[string]time.Time }

func RestoreSnoozes(rows map[string]time.Time) Snoozes { return Snoozes{until: maps.Clone(rows)} }

func (s Snoozes) Rows() map[string]time.Time {
	rows := maps.Clone(s.until)
	if rows == nil {
		return map[string]time.Time{}
	}
	return rows
}

func (s Snoozes) Active(now time.Time) map[string]time.Time {
	active := map[string]time.Time{}
	for key, until := range s.until {
		if until.After(now) {
			active[key] = until
		}
	}
	return active
}

func (s Snoozes) Hides(key string, now time.Time) bool {
	until, ok := s.until[key]
	return ok && until.After(now)
}

func (s Snoozes) DropEnded(needs []Need, now time.Time) (Snoozes, []Event) {
	waiting := make(map[string]bool, len(needs))
	for _, need := range needs {
		waiting[need.Key] = true
	}
	next := Snoozes{until: s.Active(now)}
	var events []Event
	for _, key := range slices.Sorted(maps.Keys(next.until)) {
		if !waiting[key] {
			delete(next.until, key)
			events = append(events, NeedWoken{Key: key, At: now})
		}
	}
	return next, events
}

func (s Snoozes) Without(needs []Need, now time.Time) []Need {
	kept := make([]Need, 0, len(needs))
	for _, need := range needs {
		if !s.Hides(need.Key, now) {
			kept = append(kept, need)
		}
	}
	return kept
}

func (s Snoozes) Snooze(key string, until, now time.Time) (Snoozes, []Event) {
	until = until.UTC()
	previous, was := s.until[key]
	next := Snoozes{until: s.Active(now)}
	if !until.After(now) {
		return next, nil
	}
	next.until[key] = until
	if was && previous.Equal(until) {
		return next, nil
	}
	return next, []Event{NeedSnoozed{Key: key, Until: until, At: now}}
}

func (s Snoozes) Wake(key string, now time.Time) (Snoozes, []Event) {
	hidden := s.Hides(key, now)
	next := Snoozes{until: s.Active(now)}
	delete(next.until, key)
	if !hidden {
		return next, nil
	}
	return next, []Event{NeedWoken{Key: key, At: now}}
}

type NeedSnoozed struct {
	Key   string
	Until time.Time
	At    time.Time
}

func (NeedSnoozed) EventName() string { return "need.snoozed" }

func (e NeedSnoozed) OccurredAt() time.Time { return e.At }

type NeedWoken struct {
	Key string
	At  time.Time
}

func (NeedWoken) EventName() string { return "need.woken" }

func (e NeedWoken) OccurredAt() time.Time { return e.At }
