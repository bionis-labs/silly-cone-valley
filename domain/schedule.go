package domain

import (
	"crypto/sha256"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"uuid"
)

const (
	MaxSchedules                 = 200
	maxScheduleNameRunes         = 80
	maxScheduleInstructionsRunes = 20000
)

type ScheduleID string

func ParseScheduleID(s string) (ScheduleID, error) {
	id, err := parseUUID("schedule_id", s)
	return ScheduleID(id), err
}

func (id ScheduleID) String() string { return string(id) }

type ScheduleAction string

const (
	ActionTell ScheduleAction = "tell"
	ActionGoal ScheduleAction = "goal"
)

type ScheduleMaker string

const (
	ScheduleByOwner ScheduleMaker = "owner"
	ScheduleByHost  ScheduleMaker = "host"
)

type ScheduleState string

const (
	ScheduleWaiting  ScheduleState = "waiting"
	ScheduleFiring   ScheduleState = "firing"
	SchedulePaused   ScheduleState = "paused"
	ScheduleOff      ScheduleState = "off"
	ScheduleHostBusy ScheduleState = "host_busy"
	ScheduleFailed   ScheduleState = "failed"
)

type ScheduleInput struct {
	Name         string
	Project      string
	Every        int
	Days         []string
	Time         string
	Path         string
	Rules        []ScheduleRuleInput
	Match        string
	Repeat       string
	Pause        int
	Action       string
	Instructions string
}

type ScheduleSpec struct {
	name         string
	project      ProjectID
	trigger      ScheduleTrigger
	watch        *ScheduleWatch
	action       ScheduleAction
	instructions string
}

func ParseSchedule(in ScheduleInput) (ScheduleSpec, error) {
	name, err := boundedText("name", validText(in.Name), maxScheduleNameRunes)
	if err != nil {
		return ScheduleSpec{}, err
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return ScheduleSpec{}, invalid("name", "is one line")
	}
	instructions, err := boundedText("instructions", validText(in.Instructions), maxScheduleInstructionsRunes)
	if err != nil {
		return ScheduleSpec{}, err
	}
	spec := ScheduleSpec{name: name, instructions: instructions, action: ScheduleAction(in.Action)}
	if spec.action != ActionTell && spec.action != ActionGoal {
		return ScheduleSpec{}, invalid("action", "is tell or goal")
	}
	if in.Project != "" {
		if spec.project, err = ParseProjectID(in.Project); err != nil {
			return ScheduleSpec{}, invalid("project", "is not a project id")
		}
	}
	if spec.action == ActionGoal && spec.project == "" {
		return ScheduleSpec{}, invalid("project", "is needed to start a goal")
	}
	if spec.trigger, err = parseScheduleTrigger(in); err != nil {
		return ScheduleSpec{}, err
	}
	if spec.watch, err = parseScheduleWatch(in); err != nil {
		return ScheduleSpec{}, err
	}
	return spec, nil
}

func (s ScheduleSpec) Name() string { return s.name }

func (s ScheduleSpec) Project() ProjectID { return s.project }

func (s ScheduleSpec) Action() ScheduleAction { return s.action }

func (s ScheduleSpec) Instructions() string { return s.instructions }

func (s ScheduleSpec) Watch() *ScheduleWatch {
	if s.watch == nil {
		return nil
	}
	w := *s.watch
	w.Rules = slices.Clone(w.Rules)
	return &w
}

func (s ScheduleSpec) Input() ScheduleInput {
	in := ScheduleInput{
		Name: s.name, Project: s.project.String(), Every: s.trigger.every, Days: slices.Clone(s.trigger.days),
		Action: string(s.action), Instructions: s.instructions,
	}
	if s.trigger.every == 0 {
		in.Time = s.trigger.at.String()
	}
	if w := s.watch; w != nil {
		in.Path, in.Match, in.Repeat, in.Pause = w.Path, string(w.Match), string(w.Repeat), w.Pause
		for _, rule := range w.Rules {
			in.Rules = append(in.Rules, rule.input())
		}
	}
	return in
}

func CheckScheduleCount(existing int) error {
	if existing >= MaxSchedules {
		return conflict("there are " + strconv.Itoa(MaxSchedules) + " schedules already, remove one first")
	}
	return nil
}

type ScheduleProgress struct {
	Since     time.Time
	LastCheck time.Time
	LastRun   time.Time
	LastGoal  GoalID
	Reading   ScheduleReading
	Firing    bool
	PauseLeft int
	Waiting   string
	Failure   string
	Reported  bool
}

type Schedule struct {
	id       ScheduleID
	spec     ScheduleSpec
	madeBy   ScheduleMaker
	on       bool
	progress ScheduleProgress
}

func stamp(t time.Time) time.Time { return t.UTC().Round(0) }

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func validText(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

func NewSchedule(id ScheduleID, spec ScheduleSpec, by ScheduleMaker, at time.Time) (Schedule, []Event) {
	s := Schedule{id: id, spec: spec, madeBy: by, on: true, progress: ScheduleProgress{Since: stamp(at)}}
	return s, []Event{ScheduleSaved{ScheduleID: id, Definition: spec.Input(), By: by, At: at}}
}

func (s Schedule) ID() ScheduleID { return s.id }

func (s Schedule) Spec() ScheduleSpec { return s.spec }

func (s Schedule) MadeBy() ScheduleMaker { return s.madeBy }

func (s Schedule) On() bool { return s.on }

func (s Schedule) Progress() ScheduleProgress {
	p := s.progress
	p.Reading = p.Reading.clone()
	return p
}

func (s Schedule) State() ScheduleState {
	switch p := s.progress; {
	case !s.on:
		return ScheduleOff
	case p.Failure != "":
		return ScheduleFailed
	case p.Waiting != "":
		return ScheduleHostBusy
	case p.PauseLeft > 0:
		return SchedulePaused
	case p.Firing:
		return ScheduleFiring
	}
	return ScheduleWaiting
}

func (s Schedule) fresh(at time.Time) Schedule {
	s.progress = ScheduleProgress{Since: stamp(at), LastRun: s.progress.LastRun, LastGoal: s.progress.LastGoal}
	return s
}

func (s Schedule) Edit(spec ScheduleSpec, by ScheduleMaker, at time.Time) (Schedule, []Event) {
	if reflect.DeepEqual(s.spec, spec) {
		return s, nil
	}
	s.spec, s.madeBy = spec, by
	return s.fresh(at), []Event{ScheduleSaved{ScheduleID: s.id, Definition: spec.Input(), By: by, At: at}}
}

func (s Schedule) Switch(on bool, at time.Time) (Schedule, []Event) {
	if s.on == on {
		return s, nil
	}
	s.on = on
	if on {
		s = s.fresh(at)
	} else {
		s.progress.Waiting = ""
	}
	return s, []Event{ScheduleSwitched{ScheduleID: s.id, On: on, At: at}}
}

func (s Schedule) Remove(at time.Time) []Event {
	return []Event{ScheduleRemoved{ScheduleID: s.id, At: at}}
}

func (s Schedule) Checked(reading ScheduleReading, openGoal bool, now time.Time) (Schedule, bool) {
	p := &s.progress
	p.Since, p.LastCheck, p.Failure, p.Reported = later(p.Since, stamp(now)), stamp(now), "", false
	watch := s.spec.watch
	if watch == nil {
		return s, true
	}
	p.Reading = watch.Judge(reading.clone())
	holds := p.Reading.Holds
	fires := holds
	switch watch.Repeat {
	case RepeatOnce:
		fires = holds && !p.Firing
	case RepeatNoOpenGoal:
		fires = holds && !openGoal
	case RepeatPause:
		if p.PauseLeft > 0 {
			p.PauseLeft--
			fires = false
		} else if fires {
			p.PauseLeft = watch.Pause
		}
	}
	p.Firing = holds
	return s, fires
}

func (s Schedule) Read(reading ScheduleReading) Schedule {
	s.progress.Reading = reading.clone()
	return s
}

func (s Schedule) Fired(goal GoalID, at time.Time) (Schedule, []Event) {
	s.progress.LastRun, s.progress.Failure = stamp(at), ""
	if goal != "" {
		s.progress.LastGoal = goal
	}
	return s, []Event{ScheduleFired{ScheduleID: s.id, GoalID: goal, At: at}}
}

func (s Schedule) Failed(reason string, now time.Time) Schedule {
	s.progress.Since, s.progress.LastCheck, s.progress.Failure = later(s.progress.Since, stamp(now)), stamp(now), validText(reason)
	return s
}

func (s Schedule) Unreported() bool {
	return s.on && s.progress.Failure != "" && !s.progress.Reported
}

func (s Schedule) Reported() Schedule {
	s.progress.Reported = true
	return s
}

func (s Schedule) Failing(reason string) Schedule {
	s.progress.Failure = validText(reason)
	return s
}

func (s Schedule) Undelivered(reason string) Schedule {
	s.progress.Waiting, s.progress.Reported = "", true
	return s.Failing(reason)
}

func (s Schedule) Wait(message string) Schedule {
	if s.progress.Waiting == "" {
		s.progress.Waiting = validText(message)
	}
	return s
}

func (s Schedule) Sent() Schedule {
	s.progress.Waiting = ""
	return s
}

func (s Schedule) GoalIDFor(due time.Time) GoalID {
	sum := sha256.Sum256([]byte("scv-scheduled-goal\x00" + s.id.String() + "\x00" + due.UTC().Format(time.RFC3339Nano)))
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = id[6]&0x0f | 0x50
	id[8] = id[8]&0x3f | 0x80
	return GoalID(id.String())
}

type ScheduleSnapshot struct {
	ID         ScheduleID
	Definition ScheduleInput
	MadeBy     ScheduleMaker
	On         bool
	Progress   ScheduleProgress
}

func (s Schedule) Snapshot() ScheduleSnapshot {
	return ScheduleSnapshot{ID: s.id, Definition: s.spec.Input(), MadeBy: s.madeBy, On: s.on, Progress: s.Progress()}
}

func RestoreSchedule(snap ScheduleSnapshot) (Schedule, error) {
	id, err := ParseScheduleID(snap.ID.String())
	if err != nil {
		return Schedule{}, err
	}
	spec, err := ParseSchedule(snap.Definition)
	if err != nil {
		return Schedule{}, err
	}
	if snap.MadeBy != ScheduleByOwner && snap.MadeBy != ScheduleByHost {
		return Schedule{}, invalid("made_by", "is owner or host")
	}
	progress := snap.Progress
	progress.Reading = progress.Reading.clone()
	return Schedule{id: id, spec: spec, madeBy: snap.MadeBy, on: snap.On, progress: progress}, nil
}
