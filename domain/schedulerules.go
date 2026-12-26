package domain

import (
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxScheduleRules   = 20
	maxRuleFieldRunes  = 100
	maxRuleWhereRunes  = 500
	maxRuleWithinMins  = 365 * minutesPerDay
	maxSchedulePause   = 1000
	scheduleFileSuffix = ".jsonl"
)

type ScheduleMeasure string

const (
	MeasureCount   ScheduleMeasure = "count"
	MeasureSum     ScheduleMeasure = "sum"
	MeasureAvg     ScheduleMeasure = "avg"
	MeasureMin     ScheduleMeasure = "min"
	MeasureMax     ScheduleMeasure = "max"
	MeasureSilence ScheduleMeasure = "silence"
)

func (m ScheduleMeasure) readsAField() bool {
	return m == MeasureSum || m == MeasureAvg || m == MeasureMin || m == MeasureMax
}

type ScheduleOperator string

const (
	OverNumber    ScheduleOperator = ">"
	AtLeastNumber ScheduleOperator = ">="
	UnderNumber   ScheduleOperator = "<"
	AtMostNumber  ScheduleOperator = "<="
	EqualsNumber  ScheduleOperator = "="
	DiffersNumber ScheduleOperator = "!="
)

var scheduleOperators = []ScheduleOperator{OverNumber, AtLeastNumber, UnderNumber, AtMostNumber, EqualsNumber, DiffersNumber}

func (o ScheduleOperator) compare(value, number float64) bool {
	switch o {
	case OverNumber:
		return value > number
	case AtLeastNumber:
		return value >= number
	case UnderNumber:
		return value < number
	case AtMostNumber:
		return value <= number
	case EqualsNumber:
		return value == number
	}
	return value != number
}

type ScheduleMatch string

const (
	MatchAll ScheduleMatch = "all"
	MatchAny ScheduleMatch = "any"
)

type ScheduleRepeat string

const (
	RepeatOnce       ScheduleRepeat = "once"
	RepeatEvery      ScheduleRepeat = "every"
	RepeatNoOpenGoal ScheduleRepeat = "no_open_goal"
	RepeatPause      ScheduleRepeat = "pause"
)

type ScheduleRuleInput struct {
	Measure string
	Field   string
	Minus   string
	Where   string
	Within  int
	Op      string
	Number  float64
}

type ScheduleRule struct {
	Measure ScheduleMeasure
	Field   string
	Minus   string
	Where   string
	Within  time.Duration
	Op      ScheduleOperator
	Number  float64
}

func (r ScheduleRule) input() ScheduleRuleInput {
	return ScheduleRuleInput{Measure: string(r.Measure), Field: r.Field, Minus: r.Minus, Where: r.Where, Within: int(r.Within / time.Minute), Op: string(r.Op), Number: r.Number}
}

type RuleReading struct {
	Value float64
	Known bool
	Holds bool
}

func (r ScheduleRule) Read(value float64, known bool) RuleReading {
	if !known || math.IsNaN(value) || math.IsInf(value, 0) {
		return RuleReading{Holds: r.Measure == MeasureSilence && (r.Op == OverNumber || r.Op == AtLeastNumber)}
	}
	return RuleReading{Value: value, Known: true, Holds: r.Op.compare(value, r.Number)}
}

type ScheduleReading struct {
	Rules   []RuleReading
	Lines   int
	Skipped int
	Holds   bool
	Samples []string
}

func (r ScheduleReading) clone() ScheduleReading {
	r.Rules, r.Samples = slices.Clone(r.Rules), slices.Clone(r.Samples)
	return r
}

type ScheduleWatch struct {
	Path   string
	Rules  []ScheduleRule
	Match  ScheduleMatch
	Repeat ScheduleRepeat
	Pause  int
}

func (w ScheduleWatch) Judge(r ScheduleReading) ScheduleReading {
	holds := func(rule RuleReading) bool { return rule.Holds }
	r.Samples = slices.Clone(r.Samples)
	for i, sample := range r.Samples {
		r.Samples[i] = validText(sample)
	}
	switch {
	case len(r.Rules) != len(w.Rules):
		r.Holds = false
	case w.Match == MatchAny:
		r.Holds = slices.ContainsFunc(r.Rules, holds)
	default:
		r.Holds = !slices.ContainsFunc(r.Rules, func(rule RuleReading) bool { return !rule.Holds })
	}
	return r
}

func parseScheduleWatch(in ScheduleInput) (*ScheduleWatch, error) {
	if in.Path == "" {
		if len(in.Rules) > 0 || in.Match != "" || in.Repeat != "" || in.Pause != 0 {
			return nil, invalid("path", "names the file the rules read")
		}
		return nil, nil
	}
	if !filepath.IsAbs(in.Path) || filepath.Clean(in.Path) != in.Path || !strings.HasSuffix(in.Path, scheduleFileSuffix) || strings.ContainsRune(in.Path, 0) || !utf8.ValidString(in.Path) {
		return nil, invalid("path", "must be a clean absolute path ending in "+scheduleFileSuffix)
	}
	if len(in.Rules) < 1 || len(in.Rules) > maxScheduleRules {
		return nil, invalid("rules", "needs 1 to "+strconv.Itoa(maxScheduleRules)+" rules")
	}
	w := &ScheduleWatch{Path: in.Path, Match: ScheduleMatch(in.Match), Repeat: ScheduleRepeat(in.Repeat), Pause: in.Pause}
	if w.Match == "" {
		w.Match = MatchAll
	}
	if w.Repeat == "" {
		w.Repeat = RepeatOnce
	}
	if w.Match != MatchAll && w.Match != MatchAny {
		return nil, invalid("match", "is all or any")
	}
	switch w.Repeat {
	case RepeatOnce, RepeatEvery, RepeatPause:
	case RepeatNoOpenGoal:
		if ScheduleAction(in.Action) != ActionGoal {
			return nil, invalid("repeat", "no_open_goal needs a schedule that starts a goal")
		}
	default:
		return nil, invalid("repeat", "is once, every, no_open_goal or pause")
	}
	if paused := w.Repeat == RepeatPause; paused && (w.Pause < 1 || w.Pause > maxSchedulePause) || !paused && w.Pause != 0 {
		return nil, invalid("pause", "is 1 to "+strconv.Itoa(maxSchedulePause)+" checks, and only for the pause mode")
	}
	for i, raw := range in.Rules {
		rule, err := parseScheduleRule("rules["+strconv.Itoa(i)+"].", raw)
		if err != nil {
			return nil, err
		}
		w.Rules = append(w.Rules, rule)
	}
	return w, nil
}

func parseScheduleRule(at string, in ScheduleRuleInput) (ScheduleRule, error) {
	r := ScheduleRule{
		Measure: ScheduleMeasure(in.Measure), Field: validText(strings.TrimSpace(in.Field)), Minus: validText(strings.TrimSpace(in.Minus)), Where: validText(strings.TrimSpace(in.Where)),
		Within: time.Duration(in.Within) * time.Minute, Op: ScheduleOperator(in.Op), Number: in.Number,
	}
	switch {
	case r.Measure != MeasureCount && r.Measure != MeasureSilence && !r.Measure.readsAField():
		return r, invalid(at+"measure", "is count, sum, avg, min, max or silence")
	case r.Measure.readsAField() && r.Field == "":
		return r, invalid(at+"field", "names the field "+in.Measure+" reads")
	case !r.Measure.readsAField() && r.Field != "":
		return r, invalid(at+"field", "is not used by "+in.Measure)
	case !r.Measure.readsAField() && r.Minus != "":
		return r, invalid(at+"minus", "is not used by "+in.Measure)
	case utf8.RuneCountInString(r.Field) > maxRuleFieldRunes:
		return r, invalid(at+"field", "is at most "+strconv.Itoa(maxRuleFieldRunes)+" characters")
	case utf8.RuneCountInString(r.Minus) > maxRuleFieldRunes:
		return r, invalid(at+"minus", "is at most "+strconv.Itoa(maxRuleFieldRunes)+" characters")
	case utf8.RuneCountInString(r.Where) > maxRuleWhereRunes:
		return r, invalid(at+"where", "is at most "+strconv.Itoa(maxRuleWhereRunes)+" characters")
	case r.Measure == MeasureSilence && in.Within != 0:
		return r, invalid(at+"within", "is not used by silence")
	case in.Within < 0 || in.Within > maxRuleWithinMins:
		return r, invalid(at+"within", "is 1 to "+strconv.Itoa(maxRuleWithinMins)+" minutes")
	case !slices.Contains(scheduleOperators, r.Op):
		return r, invalid(at+"operator", "is >, >=, <, <=, = or !=")
	case math.IsNaN(r.Number) || math.IsInf(r.Number, 0):
		return r, invalid(at+"number", "must be a finite number")
	}
	return r, nil
}
