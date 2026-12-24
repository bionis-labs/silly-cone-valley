package httpapi

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedules"
)

const maxScheduleDraft = 64 << 10

type scheduleRuleDTO struct {
	Measure  string  `json:"measure"`
	Field    string  `json:"field,omitempty"`
	Minus    string  `json:"minus,omitempty"`
	Where    string  `json:"where,omitempty"`
	Within   int     `json:"within,omitzero"`
	Operator string  `json:"operator"`
	Number   float64 `json:"number"`
}

type scheduleDefinition struct {
	Name         string            `json:"name"`
	Project      string            `json:"project,omitempty"`
	Every        int               `json:"every,omitzero"`
	Days         []string          `json:"days,omitempty"`
	Time         string            `json:"time,omitempty"`
	Path         string            `json:"path,omitempty"`
	Rules        []scheduleRuleDTO `json:"rules,omitempty"`
	Match        string            `json:"match,omitempty"`
	Repeat       string            `json:"repeat,omitempty"`
	Pause        int               `json:"pause,omitzero"`
	Action       string            `json:"action"`
	Instructions string            `json:"instructions"`
}

func (d scheduleDefinition) input() domain.ScheduleInput {
	in := domain.ScheduleInput{
		Name: d.Name, Project: d.Project, Every: d.Every, Days: d.Days, Time: d.Time, Path: d.Path,
		Match: d.Match, Repeat: d.Repeat, Pause: d.Pause, Action: d.Action, Instructions: d.Instructions,
	}
	for _, r := range d.Rules {
		in.Rules = append(in.Rules, domain.ScheduleRuleInput{Measure: r.Measure, Field: r.Field, Minus: r.Minus, Where: r.Where, Within: r.Within, Op: r.Operator, Number: r.Number})
	}
	return in
}

func scheduleDefinitionOf(in domain.ScheduleInput) scheduleDefinition {
	d := scheduleDefinition{
		Name: in.Name, Project: in.Project, Every: in.Every, Days: in.Days, Time: in.Time, Path: in.Path,
		Match: in.Match, Repeat: in.Repeat, Pause: in.Pause, Action: in.Action, Instructions: in.Instructions,
	}
	for _, r := range in.Rules {
		d.Rules = append(d.Rules, scheduleRuleDTO{Measure: r.Measure, Field: r.Field, Minus: r.Minus, Where: r.Where, Within: r.Within, Operator: r.Op, Number: r.Number})
	}
	return d
}

type ruleReadingDTO struct {
	Value *float64 `json:"value"`
	Holds bool     `json:"holds"`
}

type scheduleReadingDTO struct {
	Rules   []ruleReadingDTO `json:"rules"`
	Lines   int              `json:"lines"`
	Skipped int              `json:"skipped"`
	Holds   bool             `json:"holds"`
}

func scheduleReadingOf(r domain.ScheduleReading) scheduleReadingDTO {
	dto := scheduleReadingDTO{Rules: make([]ruleReadingDTO, len(r.Rules)), Lines: r.Lines, Skipped: r.Skipped, Holds: r.Holds}
	for i, rule := range r.Rules {
		dto.Rules[i] = ruleReadingDTO{Holds: rule.Holds}
		if rule.Known {
			dto.Rules[i].Value = new(rule.Value)
		}
	}
	return dto
}

type scheduleDTO struct {
	ID string `json:"id"`
	scheduleDefinition
	On          bool                `json:"on"`
	MadeBy      string              `json:"made_by"`
	State       string              `json:"state"`
	Failure     string              `json:"failure"`
	NextAt      *string             `json:"next_at"`
	LastCheckAt *string             `json:"last_check_at"`
	LastRunAt   *string             `json:"last_run_at"`
	LastGoal    string              `json:"last_goal"`
	Readings    *scheduleReadingDTO `json:"readings"`
}

type schedulesResponse struct {
	AsOfSeq       uint64        `json:"as_of_seq"`
	SignalsFolder string        `json:"signals_folder"`
	Schedules     []scheduleDTO `json:"schedules"`
}

func optionalTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	return new(t.UTC().Format(time.RFC3339Nano))
}

func scheduleDTOOf(entry schedules.Entry) scheduleDTO {
	s := entry.Schedule
	progress := s.Progress()
	dto := scheduleDTO{
		ID: s.ID().String(), scheduleDefinition: scheduleDefinitionOf(s.Spec().Input()), On: s.On(), MadeBy: string(s.MadeBy()),
		State: string(s.State()), Failure: progress.Failure, NextAt: optionalTime(entry.NextAt),
		LastCheckAt: optionalTime(progress.LastCheck), LastRunAt: optionalTime(progress.LastRun), LastGoal: progress.LastGoal.String(),
	}
	if len(progress.Reading.Rules) > 0 {
		dto.Readings = new(scheduleReadingOf(progress.Reading))
	}
	return dto
}

type savePayload struct {
	ScheduleID string `json:"schedule_id"`
	scheduleDefinition
}

type scheduleRef struct {
	ScheduleID string `json:"schedule_id"`
}

type scheduleSwitchPayload struct {
	ScheduleID string `json:"schedule_id"`
	On         *bool  `json:"on"`
}

var scheduleCommands = map[string]commandSpec{
	"schedule.save":   spec(`{"schedule_id": "absent for a new one", "name": "...", "action": "tell|goal", "instructions": "...", "project": "for a goal", "every": "minutes, or days and time", "path": "a .jsonl file, with rules", "rules": [{"measure": "count|sum|avg|min|max|silence", "operator": ">", "number": 0}], "match": "all|any", "repeat": "once|every|no_open_goal|pause", "pause": "checks"}`, bound((*Server).saveSchedule)),
	"schedule.switch": spec(`{"schedule_id": "...", "on": false}`, bound((*Server).switchSchedule)),
	"schedule.remove": spec(`{"schedule_id": "..."}`, bound((*Server).removeSchedule)),
	"schedule.run":    spec(`{"schedule_id": "..."}`, bound((*Server).runSchedule)),
}

func scheduleAnswer(entry schedules.Entry, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return scheduleDTOOf(entry), nil
}

func (s *Server) saveSchedule(ctx context.Context, p savePayload) (any, error) {
	return scheduleAnswer(s.opts.Schedules.Save(ctx, p.ScheduleID, p.input(), domain.ScheduleByOwner))
}

func (s *Server) switchSchedule(ctx context.Context, p scheduleSwitchPayload) (any, error) {
	if p.On == nil {
		return nil, &domain.ValidationError{Field: "on", Reason: "on must be true or false"}
	}
	return scheduleAnswer(s.opts.Schedules.Switch(ctx, p.ScheduleID, *p.On))
}

func (s *Server) removeSchedule(ctx context.Context, p scheduleRef) (any, error) {
	if err := s.opts.Schedules.Remove(ctx, p.ScheduleID); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

func (s *Server) runSchedule(ctx context.Context, p scheduleRef) (any, error) {
	return scheduleAnswer(s.opts.Schedules.RunNow(ctx, p.ScheduleID))
}

func (s *Server) schedulesSnapshot(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Schedules.List(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := schedulesResponse{AsOfSeq: list.AsOf, SignalsFolder: s.opts.Schedules.SignalsFolder(), Schedules: []scheduleDTO{}}
	for _, entry := range list.Entries {
		out.Schedules = append(out.Schedules, scheduleDTOOf(entry))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) previewSchedule(w http.ResponseWriter, r *http.Request) {
	var draft scheduleDefinition
	if err := json.UnmarshalRead(http.MaxBytesReader(w, r.Body, maxScheduleDraft), &draft, json.RejectUnknownMembers(true)); err != nil {
		s.problem(w, http.StatusBadRequest, "invalid", "expected the path, rules and match of a schedule")
		return
	}
	reading, err := s.opts.Schedules.Preview(r.Context(), draft.input())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, scheduleReadingOf(reading))
}
