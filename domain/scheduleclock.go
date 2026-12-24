package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxEveryMinutes   = minutesPerDay
	trustedClockAhead = 24 * time.Hour
)

var scheduleDays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

type ScheduleTrigger struct {
	every int
	days  []string
	at    TimeOfDay
}

func parseScheduleTrigger(in ScheduleInput) (ScheduleTrigger, error) {
	timed := in.Time != "" || len(in.Days) > 0
	if in.Every != 0 || !timed {
		if timed || in.Every < 1 || in.Every > maxEveryMinutes {
			return ScheduleTrigger{}, invalid("every", "is 1 to "+strconv.Itoa(maxEveryMinutes)+" minutes, or give days and a time instead")
		}
		return ScheduleTrigger{every: in.Every}, nil
	}
	var days []string
	for _, day := range scheduleDays {
		if slices.Contains(in.Days, day) {
			days = append(days, day)
		}
	}
	if len(days) == 0 || len(days) != len(in.Days) {
		return ScheduleTrigger{}, invalid("days", "needs 1 to 7 of "+strings.Join(scheduleDays, ", ")+", each once")
	}
	clock, err := time.Parse("15:04", in.Time)
	if err != nil || len(in.Time) != len("15:04") {
		return ScheduleTrigger{}, invalid("time", "is a time like 09:30")
	}
	return ScheduleTrigger{days: days, at: timeOfDayOf(clock)}, nil
}

func (t ScheduleTrigger) after(from time.Time, loc *time.Location) time.Time {
	if t.every > 0 {
		return from.Add(time.Duration(t.every) * time.Minute)
	}
	day := dayOf(from.In(loc))
	for range len(scheduleDays) + 2 {
		if slices.Contains(t.days, day.weekday()) {
			if at := instantOf(day, t.at, loc); at.After(from) {
				return at
			}
		}
		day = day.next()
	}
	return time.Time{}
}

func (d calendarDay) weekday() string {
	return strings.ToLower(time.Date(d.year, d.month, d.day, 12, 0, 0, 0, time.UTC).Weekday().String()[:3])
}

func (s Schedule) Due(now time.Time, loc *time.Location) (at time.Time, late time.Duration, due bool) {
	if !s.on {
		return time.Time{}, 0, false
	}
	now = now.Round(0)
	at = s.spec.trigger.after(s.progress.Since, loc)
	if at.IsZero() || at.After(now) {
		return time.Time{}, 0, false
	}
	return at.UTC(), now.Sub(at), true
}

func (s Schedule) Skipped(now time.Time, loc *time.Location) int {
	at, late, due := s.Due(now, loc)
	if !due {
		return 0
	}
	if every := s.spec.trigger.every; every > 0 {
		return int(late / (time.Duration(every) * time.Minute))
	}
	skipped := 0
	for next := s.spec.trigger.after(at, loc); !next.IsZero() && !next.After(now); next = s.spec.trigger.after(next, loc) {
		skipped++
	}
	return skipped
}

func (s Schedule) Next(now time.Time, loc *time.Location) time.Time {
	if !s.on {
		return time.Time{}
	}
	now = now.Round(0)
	if at := s.spec.trigger.after(s.progress.Since, loc); at.After(now) {
		return at.UTC()
	}
	return now.UTC()
}

func (s Schedule) Settle(now time.Time) (Schedule, bool) {
	now = stamp(now)
	tolerated := time.Duration(0)
	if s.spec.trigger.every == 0 {
		tolerated = trustedClockAhead
	}
	if s.progress.Since.Sub(now) <= tolerated {
		return s, false
	}
	s.progress.Since = now
	return s, true
}
