package domain

import "time"

type ScheduleChange string

const (
	ScheduleMade    ScheduleChange = "made"
	ScheduleChanged ScheduleChange = "changed"
	ScheduleRemoval ScheduleChange = "removed"
)

type ScheduleNote struct {
	ScheduleID ScheduleID
	Persona    PersonaID
	Run        RunID
	Change     ScheduleChange
	Name       string
	Was        string
	At         time.Time
}

type ScheduleCard struct {
	ScheduleNote
	Seq uint64
}
