package domain

import "time"

type ScheduleSaved struct {
	ScheduleID ScheduleID
	Definition ScheduleInput
	By         ScheduleMaker
	At         time.Time
}

func (ScheduleSaved) EventName() string { return "schedule.saved" }

func (e ScheduleSaved) OccurredAt() time.Time { return e.At }

type ScheduleSwitched struct {
	ScheduleID ScheduleID
	On         bool
	At         time.Time
}

func (ScheduleSwitched) EventName() string { return "schedule.switched" }

func (e ScheduleSwitched) OccurredAt() time.Time { return e.At }

type ScheduleRemoved struct {
	ScheduleID ScheduleID
	At         time.Time
}

func (ScheduleRemoved) EventName() string { return "schedule.removed" }

func (e ScheduleRemoved) OccurredAt() time.Time { return e.At }

type ScheduleFired struct {
	ScheduleID ScheduleID
	GoalID     GoalID
	At         time.Time
}

func (ScheduleFired) EventName() string { return "schedule.fired" }

func (e ScheduleFired) OccurredAt() time.Time { return e.At }
