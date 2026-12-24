package domain_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestFrameScheduleRun_FitsAGoalBriefByDroppingOldSamplesBeforeCuttingInstructions(t *testing.T) {
	long := strings.Repeat("a ", 1500)
	in := domain.ScheduleInput{
		Name: "Errors", Project: "6f9619ff-8b86-4d01-b42d-00cf4fc964ff", Every: 5, Path: "/var/log/errors.jsonl", Action: "goal", Instructions: long,
		Rules: []domain.ScheduleRuleInput{{Measure: "count", Where: strings.Repeat("w", 500), Op: ">", Number: 1}},
	}
	spec, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByHost, time.Unix(0, 0))
	reading := domain.ScheduleReading{Rules: []domain.RuleReading{{Value: 2, Known: true, Holds: true}}, Samples: []string{"oldest" + strings.Repeat("o", 290), "newest" + strings.Repeat("n", 290)}}

	brief, data, err := domain.FrameScheduleRun(s, domain.ScheduleRun{Reading: reading}, func() string { return "MARK" })

	require.NoError(t, err)
	require.LessOrEqual(t, utf8.RuneCountInString(brief), 4000)
	require.Contains(t, brief, strings.TrimSpace(long))
	require.Contains(t, brief, "The host made this schedule.")
	require.True(t, strings.HasSuffix(brief, "a a"))
	require.NotContains(t, brief, "=====")
	require.Contains(t, data, "newest")
	require.True(t, strings.HasSuffix(data, "===== SCHEDULE DATA MARK END =====\n"))
}

func TestFrameScheduleRun_RefusesWhenTheTextAlreadyHoldsEveryMarker(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "x", Every: 1, Action: "tell", Instructions: "MARK"})
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))

	_, _, err = domain.FrameScheduleRun(s, domain.ScheduleRun{}, func() string { return "MARK" })

	require.ErrorIs(t, err, domain.ErrNoFreshMarker)
}

func TestFrameScheduleRun_KeepsMarkdownAsWrittenAndShowsOnlyHiddenCharacters(t *testing.T) {
	instructions := "Do this:\n\n- one\n    - nested  item\n\n```sh\n\tif x;  then\n```"
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Weekly  report", Every: 1, Action: "tell", Instructions: instructions + "\u202e\u00a0\x1b",
		Path: "/var/log/errors.jsonl", Rules: []domain.ScheduleRuleInput{{Measure: "count", Op: ">", Number: 0}}})
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))
	run := domain.ScheduleRun{Reading: domain.ScheduleReading{Rules: []domain.RuleReading{{Value: 1, Known: true, Holds: true}}, Samples: []string{"a  b\u200b"}}}

	brief, data, err := domain.FrameScheduleRun(s, run, func() string { return "MARK" })

	require.NoError(t, err)
	text := brief + data
	require.Contains(t, data, "a  b<U+200B>")
	require.Contains(t, text, "Scheduled: Weekly  report\n")
	require.Contains(t, text, "\n"+instructions+"<U+202E>\u00a0<U+001B>\n")
	require.NotContains(t, text, "<U+0020>")
}

func TestNoReadingOrSampleCanCutTheInstructions(t *testing.T) {
	for _, action := range []string{"goal", "tell"} {
		instructions := strings.Repeat("do ", 600) + "THE END"
		rules := make([]domain.ScheduleRuleInput, 5)
		reading := domain.ScheduleReading{}
		for i := range rules {
			rules[i] = domain.ScheduleRuleInput{Measure: "max", Field: strings.Repeat("f", 100), Op: ">=", Number: 1.7e308}
			reading.Rules = append(reading.Rules, domain.RuleReading{Value: -1.7976931348623157e308, Known: true})
		}
		for range 5 {
			reading.Samples = append(reading.Samples, strings.Repeat("\u202e", 300))
		}
		spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Errors", Project: "5b1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a5b", Every: 5,
			Path: "/var/log/" + strings.Repeat("p", 300) + ".jsonl", Rules: rules, Action: action, Instructions: instructions})
		require.NoError(t, err)
		made, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))

		brief, data, err := domain.FrameScheduleRun(made, domain.ScheduleRun{Reading: reading}, func() string { return "0a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a09" })

		require.NoError(t, err)
		require.True(t, strings.HasSuffix(brief, "THE END"))
		require.Contains(t, data, ": -1.79769313486232e+308\n")
		require.Contains(t, data, "SCHEDULE DATA")
		require.LessOrEqual(t, len([]rune(data)), 4000)
		most := 20000
		if action == "goal" {
			_, err = domain.ParseBrief(brief)
			require.NoError(t, err)
		}
		require.LessOrEqual(t, len([]rune(brief+data)), most)
	}
}

func TestScheduleSample_HidesSecretsBeforeItIsCut(t *testing.T) {
	line := strings.Repeat("x", 280) + " Bearer abcdefghij0123456789TOKEN"

	require.NotContains(t, domain.ScheduleSample(line, 300), "abcdefghij")
}

func TestReadingsInWordsAreShortAndNeverRoundIntoHolding(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "x", Every: 1, Action: "tell", Instructions: "x", Path: "/var/log/e.jsonl",
		Rules: []domain.ScheduleRuleInput{
			{Measure: "silence", Op: ">", Number: 600},
			{Measure: "avg", Field: "a", Op: ">", Number: 1},
			{Measure: "avg", Field: "b", Op: ">", Number: 2000},
			{Measure: "avg", Field: "c", Op: ">=", Number: 2000},
		}})
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))
	run := domain.ScheduleRun{Reading: domain.ScheduleReading{Rules: []domain.RuleReading{
		{Value: 1200.4, Known: true, Holds: true},
		{Value: 3.10000001, Known: true, Holds: true},
		{Value: 2000.004, Known: true, Holds: true},
		{Value: 1999.996, Known: true},
	}}}

	_, data, err := domain.FrameScheduleRun(s, run, func() string { return "MARK" })

	require.NoError(t, err)
	for _, want := range []string{
		"silence (asked > 600 seconds): 1200 seconds, holds\n",
		"avg of a (asked > 1): 3.1, holds\n",
		"avg of b (asked > 2000): 2000, holds\n",
		"avg of c (asked >= 2000): 1999.996\n",
	} {
		require.Contains(t, data, want)
	}
}

func TestScheduleNoticeOf_ReadsBackWhatTheScheduleSaid(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Errors", Every: 5, Action: "tell", Instructions: "Look at\n\n- these", Path: "/var/log/e.jsonl",
		Rules: []domain.ScheduleRuleInput{{Measure: "count", Where: "level=error", Op: ">", Number: 0}}})
	require.NoError(t, err)
	mark := func() string { return "MARK" }
	reading := domain.ScheduleReading{Rules: []domain.RuleReading{{Value: 2, Known: true, Holds: true}}, Samples: []string{`{"msg":"What the schedule read from its watched file."}`}}
	read := "File: /var/log/e.jsonl\ncount where level=error (asked > 0): 2, holds\nNewest matching lines:\n" + reading.Samples[0]
	for name, tt := range map[string]struct {
		by   domain.ScheduleMaker
		run  domain.ScheduleRun
		text string
	}{
		"on time": {domain.ScheduleByOwner, domain.ScheduleRun{Reading: reading}, "Look at\n\n- these"},
		"by hand": {domain.ScheduleByHost, domain.ScheduleRun{Reading: reading, ByHand: true}, "Run by hand.\n\nLook at\n\n- these"},
		"late":    {domain.ScheduleByOwner, domain.ScheduleRun{Reading: reading, Late: 90 * time.Minute, Due: time.Date(2026, 12, 25, 16, 0, 0, 0, time.UTC)}, "It was due Fri 25 Dec 16:00 and runs 1 h 30 min late.\n\nLook at\n\n- these"},
	} {
		made, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, tt.by, time.Unix(0, 0))
		brief, data, err := domain.FrameScheduleRun(made, tt.run, mark)
		require.NoError(t, err, name)

		notice, ok := domain.ScheduleNoticeOf(brief + data)

		require.True(t, ok, name)
		require.Equal(t, domain.ScheduleNotice{Name: "Errors", Text: tt.text, Read: read}, notice, name)
	}

	made, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))
	failure, err := domain.FrameScheduleFailure(made.Failed("e.jsonl is gone", time.Unix(0, 0)), mark)
	require.NoError(t, err)
	notice, ok := domain.ScheduleNoticeOf(failure)
	require.True(t, ok)
	require.Equal(t, domain.ScheduleNotice{Name: "Errors", Text: "This schedule stopped working.", Read: "e.jsonl is gone"}, notice)

	for _, typed := range []string{"Scheduled: a call with Ana", "Scheduled: a call\nat five", "The schedule ran.\nx", ""} {
		_, ok := domain.ScheduleNoticeOf(typed)
		require.False(t, ok, typed)
	}
}
