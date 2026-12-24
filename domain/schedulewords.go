package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

const scheduleClockLayout = "Mon 2 Jan at 15:04"

var scheduleDayNames = map[string]string{"mon": "Monday", "tue": "Tuesday", "wed": "Wednesday", "thu": "Thursday", "fri": "Friday", "sat": "Saturday", "sun": "Sunday"}

func (s ScheduleSpec) WhenWords() string {
	t := s.trigger
	if t.every == 1 {
		return "Every minute"
	}
	if t.every > 0 {
		return "Every " + strconv.Itoa(t.every) + " minutes"
	}
	days := ""
	switch {
	case len(t.days) == len(scheduleDays):
		days = "day"
	case slices.Equal(t.days, scheduleDays[:5]):
		days = "weekday"
	default:
		names := make([]string, len(t.days))
		for i, day := range t.days {
			names[i] = scheduleDayNames[day]
		}
		if last := len(names) - 1; last > 0 {
			names = append(names[:last-1], names[last-1]+" and "+names[last])
		}
		days = strings.Join(names, ", ")
	}
	return "Every " + days + " at " + t.at.String()
}

func (s Schedule) TimeWords(next time.Time, loc *time.Location) string {
	words := s.spec.WhenWords()
	switch {
	case !s.on:
		return words + ", switched off"
	case next.IsZero():
		return words
	}
	return words + ", next on " + next.In(loc).Format(scheduleClockLayout)
}

func (s ScheduleSpec) ReadingWords(reading ScheduleReading) []string {
	return scheduleReadingLines(s.watch, reading)
}

func (s ScheduleSpec) RepeatWords() string {
	if s.watch == nil {
		return ""
	}
	switch s.watch.Repeat {
	case RepeatEvery:
		return "It runs at every check while the rules hold."
	case RepeatNoOpenGoal:
		return "It runs while the rules hold and no goal of this schedule is unfinished."
	case RepeatPause:
		if s.watch.Pause == 1 {
			return "After running it skips the next check."
		}
		return "After running it skips the next " + strconv.Itoa(s.watch.Pause) + " checks."
	}
	return "It runs once, then again only after the rules have stopped holding."
}

func (s ScheduleSpec) WatchWords() []string {
	if s.watch == nil {
		return nil
	}
	lines := scheduleReadingLines(s.watch, ScheduleReading{})
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimSuffix(lines[i], ": not read")
	}
	if len(s.watch.Rules) > 1 {
		lines[0] += " (" + string(s.watch.Match) + " of the rules)"
	}
	return lines
}

func GoalInWords(project string) string {
	if project == "" {
		return "starts a goal in a project that no longer exists"
	}
	return "starts a goal in " + project
}

func (s ScheduleSpec) Describe(projectName string) string {
	then := "tells the host"
	if s.action == ActionGoal {
		then = GoalInWords(projectName)
	}
	parts := append([]string{"\"" + s.name + "\": " + s.WhenWords()}, s.WatchWords()...)
	if s.watch != nil && s.watch.Repeat != RepeatOnce {
		parts = append(parts, strings.TrimSuffix(s.RepeatWords(), "."))
	}
	return strings.Join(append(parts, "then "+then+": "+s.instructions), "; ")
}
