package sqlite

import (
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type scheduleRulePayload struct {
	Measure string  `json:"measure"`
	Field   string  `json:"field,omitempty"`
	Minus   string  `json:"minus,omitempty"`
	Where   string  `json:"where,omitempty"`
	Within  int     `json:"within,omitzero"`
	Op      string  `json:"operator"`
	Number  float64 `json:"number"`
}

type scheduleDefinitionPayload struct {
	Name         string                `json:"name"`
	Project      string                `json:"project,omitempty"`
	Every        int                   `json:"every,omitzero"`
	Days         []string              `json:"days,omitempty"`
	Time         string                `json:"time,omitempty"`
	Path         string                `json:"path,omitempty"`
	Rules        []scheduleRulePayload `json:"rules,omitempty"`
	Match        string                `json:"match,omitempty"`
	Repeat       string                `json:"repeat,omitempty"`
	Pause        int                   `json:"pause,omitzero"`
	Action       string                `json:"action"`
	Instructions string                `json:"instructions"`
}

func scheduleDefinitionPayloadOf(in domain.ScheduleInput) scheduleDefinitionPayload {
	var rules []scheduleRulePayload
	for _, rule := range in.Rules {
		rules = append(rules, scheduleRulePayload(rule))
	}
	return scheduleDefinitionPayload{
		Name: in.Name, Project: in.Project, Every: in.Every, Days: in.Days, Time: in.Time, Path: in.Path, Rules: rules,
		Match: in.Match, Repeat: in.Repeat, Pause: in.Pause, Action: in.Action, Instructions: in.Instructions,
	}
}

func (p scheduleDefinitionPayload) input() domain.ScheduleInput {
	var rules []domain.ScheduleRuleInput
	for _, rule := range p.Rules {
		rules = append(rules, domain.ScheduleRuleInput(rule))
	}
	return domain.ScheduleInput{
		Name: p.Name, Project: p.Project, Every: p.Every, Days: orNil(p.Days), Time: p.Time, Path: p.Path, Rules: rules,
		Match: p.Match, Repeat: p.Repeat, Pause: p.Pause, Action: p.Action, Instructions: p.Instructions,
	}
}

type ruleReadingPayload struct {
	Value float64 `json:"value,omitzero"`
	Known bool    `json:"known,omitzero"`
	Holds bool    `json:"holds,omitzero"`
}

type scheduleProgressPayload struct {
	Since     string               `json:"since"`
	LastCheck string               `json:"last_check,omitempty"`
	LastRun   string               `json:"last_run,omitempty"`
	LastGoal  string               `json:"last_goal,omitempty"`
	Rules     []ruleReadingPayload `json:"rules,omitempty"`
	Lines     int                  `json:"lines,omitzero"`
	Skipped   int                  `json:"skipped,omitzero"`
	Holds     bool                 `json:"holds,omitzero"`
	Samples   []string             `json:"samples,omitempty"`
	Firing    bool                 `json:"firing,omitzero"`
	PauseLeft int                  `json:"pause_left,omitzero"`
	Waiting   string               `json:"waiting,omitempty"`
	Failure   string               `json:"failure,omitempty"`
	Reported  bool                 `json:"reported,omitzero"`
}

func scheduleProgressPayloadOf(p domain.ScheduleProgress) scheduleProgressPayload {
	var rules []ruleReadingPayload
	for _, rule := range p.Reading.Rules {
		rules = append(rules, ruleReadingPayload(rule))
	}
	return scheduleProgressPayload{
		Since: timeText(p.Since), LastCheck: timeText(p.LastCheck), LastRun: timeText(p.LastRun), LastGoal: p.LastGoal.String(),
		Rules: rules, Lines: p.Reading.Lines, Skipped: p.Reading.Skipped, Holds: p.Reading.Holds, Samples: p.Reading.Samples,
		Firing: p.Firing, PauseLeft: p.PauseLeft, Waiting: p.Waiting, Failure: p.Failure, Reported: p.Reported,
	}
}

func (p scheduleProgressPayload) progress() (domain.ScheduleProgress, error) {
	out := domain.ScheduleProgress{
		LastGoal: domain.GoalID(p.LastGoal), Firing: p.Firing, PauseLeft: p.PauseLeft, Waiting: p.Waiting, Failure: p.Failure, Reported: p.Reported,
		Reading: domain.ScheduleReading{Lines: p.Lines, Skipped: p.Skipped, Holds: p.Holds, Samples: orNil(p.Samples)},
	}
	for _, rule := range p.Rules {
		out.Reading.Rules = append(out.Reading.Rules, domain.RuleReading(rule))
	}
	for _, stamp := range []struct {
		text string
		into *time.Time
	}{{p.Since, &out.Since}, {p.LastCheck, &out.LastCheck}, {p.LastRun, &out.LastRun}} {
		at, err := parseTimeText(stamp.text)
		if err != nil {
			return domain.ScheduleProgress{}, err
		}
		*stamp.into = at
	}
	return out, nil
}

type scheduleSavedPayload struct {
	ScheduleID string                    `json:"schedule_id"`
	Definition scheduleDefinitionPayload `json:"definition"`
	By         string                    `json:"by"`
}

type scheduleSwitchedPayload struct {
	ScheduleID string `json:"schedule_id"`
	On         bool   `json:"on"`
}

type scheduleRemovedPayload struct {
	ScheduleID string `json:"schedule_id"`
}

type scheduleFiredPayload struct {
	ScheduleID string `json:"schedule_id"`
	GoalID     string `json:"goal_id,omitempty"`
}

func encodeScheduleEvent(e domain.Event) (any, bool) {
	switch e := e.(type) {
	case domain.ScheduleSaved:
		return scheduleSavedPayload{ScheduleID: e.ScheduleID.String(), Definition: scheduleDefinitionPayloadOf(e.Definition), By: string(e.By)}, true
	case domain.ScheduleSwitched:
		return scheduleSwitchedPayload{ScheduleID: e.ScheduleID.String(), On: e.On}, true
	case domain.ScheduleRemoved:
		return scheduleRemovedPayload{ScheduleID: e.ScheduleID.String()}, true
	case domain.ScheduleFired:
		return scheduleFiredPayload{ScheduleID: e.ScheduleID.String(), GoalID: e.GoalID.String()}, true
	}
	return nil, false
}

var scheduleDecoders = map[string]decoder{
	"schedule.saved": decodeSchedule(func(p scheduleSavedPayload, at time.Time) domain.Event {
		return domain.ScheduleSaved{ScheduleID: domain.ScheduleID(p.ScheduleID), Definition: p.Definition.input(), By: domain.ScheduleMaker(p.By), At: at}
	}),
	"schedule.switched": decodeSchedule(func(p scheduleSwitchedPayload, at time.Time) domain.Event {
		return domain.ScheduleSwitched{ScheduleID: domain.ScheduleID(p.ScheduleID), On: p.On, At: at}
	}),
	"schedule.removed": decodeSchedule(func(p scheduleRemovedPayload, at time.Time) domain.Event {
		return domain.ScheduleRemoved{ScheduleID: domain.ScheduleID(p.ScheduleID), At: at}
	}),
	"schedule.fired": decodeSchedule(func(p scheduleFiredPayload, at time.Time) domain.Event {
		return domain.ScheduleFired{ScheduleID: domain.ScheduleID(p.ScheduleID), GoalID: domain.GoalID(p.GoalID), At: at}
	}),
}

func decodeSchedule[P any](build func(P, time.Time) domain.Event) decoder {
	return func(payload string, at time.Time) (domain.Event, error) {
		p, err := decodePayload[P](payload)
		if err != nil {
			return nil, err
		}
		return build(p, at), nil
	}
}

func decodeScheduleEvent(eventType, payload string, at time.Time) (domain.Event, bool, error) {
	decode, known := scheduleDecoders[eventType]
	if !known {
		return nil, false, nil
	}
	event, err := decode(payload, at)
	return event, true, err
}
