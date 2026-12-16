package domain

import (
	"fmt"
	"slices"
	"time"
)

const minutesPerDay = 24 * 60

type TimeOfDay struct{ minutes int }

func NewTimeOfDay(minutes int) (TimeOfDay, error) {
	if minutes < 0 || minutes >= minutesPerDay {
		return TimeOfDay{}, invalid("time_of_day", fmt.Sprintf("%d minutes after midnight is not inside one day", minutes))
	}
	return TimeOfDay{minutes}, nil
}

func (t TimeOfDay) Minutes() int { return t.minutes }

func (t TimeOfDay) String() string { return fmt.Sprintf("%02d:%02d", t.minutes/60, t.minutes%60) }

func timeOfDayOf(t time.Time) TimeOfDay { return TimeOfDay{t.Hour()*60 + t.Minute()} }

type StandupSlot struct {
	at TimeOfDay
	on bool
}

var StandupOff = StandupSlot{}

func StandupAt(at TimeOfDay) StandupSlot { return StandupSlot{at: at, on: true} }

func (s StandupSlot) On() bool { return s.on }

func (s StandupSlot) At() TimeOfDay { return s.at }

type QuietHours struct {
	from, to TimeOfDay
	set      bool
}

func NewQuietHours(from, to TimeOfDay) (QuietHours, error) {
	if from == to {
		return QuietHours{}, invalid("quiet_hours", "the start and the end are the same time, so the window is empty or the whole day")
	}
	return QuietHours{from: from, to: to, set: true}, nil
}

func (q QuietHours) Contains(t TimeOfDay) bool {
	switch {
	case !q.set:
		return false
	case q.from.minutes < q.to.minutes:
		return t.minutes >= q.from.minutes && t.minutes < q.to.minutes
	default:
		return t.minutes >= q.from.minutes || t.minutes < q.to.minutes
	}
}

type calendarDay struct {
	year  int
	month time.Month
	day   int
}

func dayOf(t time.Time) calendarDay {
	year, month, day := t.Date()
	return calendarDay{year, month, day}
}

func (d calendarDay) next() calendarDay {
	year, month, day := time.Date(d.year, d.month, d.day+1, 0, 0, 0, 0, time.UTC).Date()
	return calendarDay{year, month, day}
}

func (q QuietHours) endsOn(day calendarDay, t TimeOfDay) calendarDay {
	if q.from.minutes > q.to.minutes && t.minutes >= q.from.minutes {
		return day.next()
	}
	return day
}

func NextStandup(now time.Time, slot StandupSlot, quiet QuietHours, location *time.Location, lastWritten time.Time) (time.Time, bool) {
	if !slot.on {
		return time.Time{}, false
	}
	now = now.In(location)
	day := dayOf(now)
	if !lastWritten.IsZero() && dayOf(lastWritten.In(location)) == day {
		day = day.next()
	}
	due := slot.at
	if quiet.Contains(due) {
		due = quiet.to
	}
	at := instantOf(day, due, location)
	if at.After(now) {
		return at, true
	}
	if nowTime := timeOfDayOf(now); quiet.Contains(nowTime) {
		return instantOf(quiet.endsOn(dayOf(now), nowTime), quiet.to, location), true
	}
	return now, true
}

// shortcut: a forward gap is taken to be a plain offset change, a jump can push the slot into quiet hours and a fold can answer a time before now inside them, upgrade if a zone ever skips a whole day or a fold must not write twice inside quiet hours
func instantOf(day calendarDay, t TimeOfDay, location *time.Location) time.Time {
	wall := time.Date(day.year, day.month, day.day, 0, t.minutes, 0, 0, time.UTC)
	before, after := offsetAt(wall.Add(-36*time.Hour), location), offsetAt(wall.Add(36*time.Hour), location)
	var found []time.Time
	for _, offset := range []int{before, after} {
		candidate := wall.Add(-time.Duration(offset) * time.Second)
		if int64(offsetAt(candidate, location))+candidate.Unix() == wall.Unix() {
			found = append(found, candidate)
		}
	}
	if len(found) == 0 {
		beforeTheGap := wall.Add(-time.Duration(before) * time.Second).In(location)
		start, _ := beforeTheGap.ZoneBounds()
		if start.IsZero() {
			return beforeTheGap
		}
		return start.In(location)
	}
	return slices.MinFunc(found, func(a, b time.Time) int { return a.Compare(b) }).In(location)
}

func offsetAt(instant time.Time, location *time.Location) int {
	_, offset := instant.In(location).Zone()
	return offset
}
