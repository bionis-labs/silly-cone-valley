package domain_test

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	scheduleUID  = "5a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01"
	scheduleProj = "5a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a02"
)

func validSchedule() domain.ScheduleInput {
	return domain.ScheduleInput{Name: "Errors", Every: 15, Path: "/var/log/errors.jsonl", Rules: []domain.ScheduleRuleInput{{Measure: "count", Op: ">=", Number: 3}}, Action: "tell", Instructions: "Look at the errors."}
}

func parsed(t *testing.T, change func(*domain.ScheduleInput)) domain.ScheduleSpec {
	t.Helper()
	in := validSchedule()
	change(&in)
	spec, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	return spec
}

func TestParseSchedule_EachRefusalNamesItsField(t *testing.T) {
	rule := func(change func(*domain.ScheduleRuleInput)) func(*domain.ScheduleInput) {
		return func(in *domain.ScheduleInput) { change(&in.Rules[0]) }
	}
	daily := func(change func(*domain.ScheduleInput)) func(*domain.ScheduleInput) {
		return func(in *domain.ScheduleInput) {
			in.Every, in.Time, in.Days = 0, "16:00", []string{"fri"}
			change(in)
		}
	}
	cases := map[string]struct {
		field  string
		change func(*domain.ScheduleInput)
	}{
		"no name":                    {"name", func(in *domain.ScheduleInput) { in.Name = "  " }},
		"a name of 81":               {"name", func(in *domain.ScheduleInput) { in.Name = strings.Repeat("n", 81) }},
		"a name over two lines":      {"name", func(in *domain.ScheduleInput) { in.Name = "a\nb" }},
		"no instructions":            {"instructions", func(in *domain.ScheduleInput) { in.Instructions = "" }},
		"instructions of 20001":      {"instructions", func(in *domain.ScheduleInput) { in.Instructions = strings.Repeat("i", 20001) }},
		"an unknown action":          {"action", func(in *domain.ScheduleInput) { in.Action = "shout" }},
		"a goal without a project":   {"project", func(in *domain.ScheduleInput) { in.Action = "goal" }},
		"a project that is no id":    {"project", func(in *domain.ScheduleInput) { in.Project = "web" }},
		"neither minutes nor a time": {"every", func(in *domain.ScheduleInput) { in.Every = 0 }},
		"minutes over a day":         {"every", func(in *domain.ScheduleInput) { in.Every = 1441 }},
		"negative minutes":           {"every", func(in *domain.ScheduleInput) { in.Every = -1 }},
		"minutes and a time":         {"every", func(in *domain.ScheduleInput) { in.Time = "16:00" }},
		"no days":                    {"days", daily(func(in *domain.ScheduleInput) { in.Days = nil })},
		"an unknown day":             {"days", daily(func(in *domain.ScheduleInput) { in.Days = []string{"friday"} })},
		"a day twice":                {"days", daily(func(in *domain.ScheduleInput) { in.Days = []string{"fri", "fri"} })},
		"days without a time":        {"time", daily(func(in *domain.ScheduleInput) { in.Time = "" })},
		"a time without two digits":  {"time", daily(func(in *domain.ScheduleInput) { in.Time = "9:00" })},
		"a time past midnight":       {"time", daily(func(in *domain.ScheduleInput) { in.Time = "24:00" })},
		"a relative path":            {"path", func(in *domain.ScheduleInput) { in.Path = "errors.jsonl" }},
		"a path with a broken byte":  {"path", func(in *domain.ScheduleInput) { in.Path = "/var/\xff.jsonl" }},
		"an unclean path":            {"path", func(in *domain.ScheduleInput) { in.Path = "/var/../errors.jsonl" }},
		"another extension":          {"path", func(in *domain.ScheduleInput) { in.Path = "/var/errors.log" }},
		"no rules":                   {"rules", func(in *domain.ScheduleInput) { in.Rules = nil }},
		"too many rules":             {"rules", func(in *domain.ScheduleInput) { in.Rules = slices.Repeat(in.Rules, 21) }},
		"rules with no file":         {"path", func(in *domain.ScheduleInput) { in.Path = "" }},
		"an unknown match":           {"match", func(in *domain.ScheduleInput) { in.Match = "most" }},
		"an unknown repeat":          {"repeat", func(in *domain.ScheduleInput) { in.Repeat = "twice" }},
		"no open goal without goals": {"repeat", func(in *domain.ScheduleInput) { in.Repeat = "no_open_goal" }},
		"a pause of nothing":         {"pause", func(in *domain.ScheduleInput) { in.Repeat = "pause" }},
		"a pause without the mode":   {"pause", func(in *domain.ScheduleInput) { in.Pause = 2 }},
		"an unknown measure":         {"rules[0].measure", rule(func(r *domain.ScheduleRuleInput) { r.Measure = "median" })},
		"an unknown operator":        {"rules[0].operator", rule(func(r *domain.ScheduleRuleInput) { r.Op = "=>" })},
		"a number that is not one":   {"rules[0].number", rule(func(r *domain.ScheduleRuleInput) { r.Number = math.NaN() })},
		"an endless number":          {"rules[0].number", rule(func(r *domain.ScheduleRuleInput) { r.Number = math.Inf(1) })},
		"a sum with no field":        {"rules[0].field", rule(func(r *domain.ScheduleRuleInput) { r.Measure = "sum" })},
		"a count with a field":       {"rules[0].field", rule(func(r *domain.ScheduleRuleInput) { r.Field = "ms" })},
		"a count with a minus":       {"rules[0].minus", rule(func(r *domain.ScheduleRuleInput) { r.Minus = "ms" })},
		"silence within minutes":     {"rules[0].within", rule(func(r *domain.ScheduleRuleInput) { r.Measure, r.Within = "silence", 5 })},
		"negative minutes within":    {"rules[0].within", rule(func(r *domain.ScheduleRuleInput) { r.Within = -5 })},
		"an endless filter":          {"rules[0].where", rule(func(r *domain.ScheduleRuleInput) { r.Where = strings.Repeat("a", 501) })},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			in := validSchedule()
			c.change(&in)

			_, err := domain.ParseSchedule(in)

			var refused *domain.ValidationError
			require.ErrorAs(t, err, &refused)
			require.Equal(t, c.field, refused.Field, err.Error())
		})
	}
}

func TestParseSchedule_AcceptsTheEdgesAndFillsTheDefaults(t *testing.T) {
	spec := parsed(t, func(in *domain.ScheduleInput) {
		in.Name, in.Instructions = strings.Repeat("n", 80), strings.Repeat("i", 3000)
		in.Every = 1440
		in.Rules = slices.Repeat([]domain.ScheduleRuleInput{{Measure: "avg", Field: "end", Minus: "start", Where: "level=error", Within: 60, Op: "<", Number: -1.5}}, 5)
		in.Action, in.Project, in.Repeat = "goal", scheduleProj, "no_open_goal"
	})

	require.Equal(t, "all", spec.Input().Match)
	require.Len(t, spec.Watch().Rules, 5)
	require.Equal(t, time.Hour, spec.Watch().Rules[0].Within)
	require.Equal(t, "once", parsed(t, func(*domain.ScheduleInput) {}).Input().Repeat)
}

func TestParseSchedule_ATimeTriggerKeepsItsDaysInWeekOrderAndNeedsNoFile(t *testing.T) {
	spec := parsed(t, func(in *domain.ScheduleInput) {
		in.Every, in.Time, in.Days = 0, "09:05", []string{"sun", "mon"}
		in.Path, in.Rules = "", nil
	})

	require.Equal(t, []string{"mon", "sun"}, spec.Input().Days)
	require.Nil(t, spec.Watch())
	require.Empty(t, spec.Input().Repeat)
}

func TestCheckScheduleCount_RefusesTheTwoHundredAndFirst(t *testing.T) {
	require.NoError(t, domain.CheckScheduleCount(199))
	require.ErrorIs(t, domain.CheckScheduleCount(200), domain.ErrConflict)
}

func TestSchedule_IsMadeByWhoeverWroteItsWordsLast(t *testing.T) {
	first, err := domain.ParseSchedule(domain.ScheduleInput{Name: "x", Every: 5, Action: "tell", Instructions: "one"})
	require.NoError(t, err)
	second, err := domain.ParseSchedule(domain.ScheduleInput{Name: "x", Every: 5, Action: "tell", Instructions: "two"})
	require.NoError(t, err)
	made, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", first, domain.ScheduleByOwner, time.Unix(0, 0))

	edited, _ := made.Edit(second, domain.ScheduleByHost, time.Unix(1, 0))

	require.Equal(t, domain.ScheduleByHost, edited.MadeBy())
}
