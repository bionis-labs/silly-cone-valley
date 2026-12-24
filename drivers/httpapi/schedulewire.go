package httpapi

import "github.com/bionis-labs/silly-cone-valley/domain"

type scheduleSavedData struct {
	ScheduleID string `json:"schedule_id"`
	Name       string `json:"name"`
	By         string `json:"by"`
}

type scheduleSwitchedData struct {
	ScheduleID string `json:"schedule_id"`
	On         bool   `json:"on"`
}

type scheduleRemovedData struct {
	ScheduleID string `json:"schedule_id"`
}

type scheduleFiredData struct {
	ScheduleID string `json:"schedule_id"`
	GoalID     string `json:"goal_id,omitempty"`
}

func scheduleEventData(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ScheduleSaved:
		return scheduleSavedData{ScheduleID: e.ScheduleID.String(), Name: e.Definition.Name, By: string(e.By)}, true
	case domain.ScheduleSwitched:
		return scheduleSwitchedData{ScheduleID: e.ScheduleID.String(), On: e.On}, true
	case domain.ScheduleRemoved:
		return scheduleRemovedData{ScheduleID: e.ScheduleID.String()}, true
	case domain.ScheduleFired:
		return scheduleFiredData{ScheduleID: e.ScheduleID.String(), GoalID: e.GoalID.String()}, true
	}
	return nil, false
}
