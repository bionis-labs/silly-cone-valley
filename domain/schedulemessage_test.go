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

	text, err := domain.FrameScheduleRun(s, domain.ScheduleRun{Reading: reading}, func() string { return "MARK" })

	require.NoError(t, err)
	require.LessOrEqual(t, utf8.RuneCountInString(text), 4000)
	require.Contains(t, text, strings.TrimSpace(long))
	require.Contains(t, text, "newest")
	require.NotContains(t, text, "oldest")
	require.Contains(t, text, "This schedule was made by the host.")
	require.True(t, strings.HasSuffix(text, "===== DATA MARK END ====="))
}

func TestFrameScheduleRun_RefusesWhenTheTextAlreadyHoldsEveryMarker(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "x", Every: 1, Action: "tell", Instructions: "MARK"})
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))

	_, err = domain.FrameScheduleRun(s, domain.ScheduleRun{}, func() string { return "MARK" })

	require.ErrorIs(t, err, domain.ErrNoFreshMarker)
}

func TestFrameScheduleRun_KeepsMarkdownAsWrittenAndShowsOnlyHiddenCharacters(t *testing.T) {
	instructions := "Do this:\n\n- one\n    - nested  item\n\n```sh\n\tif x;  then\n```"
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "Weekly  report", Every: 1, Action: "tell", Instructions: instructions + "\u202e\u00a0\x1b"})
	require.NoError(t, err)
	s, _ := domain.NewSchedule("7a1c2b3a-1d4e-4f50-8a9b-0c1d2e3f4a01", spec, domain.ScheduleByOwner, time.Unix(0, 0))
	run := domain.ScheduleRun{Reading: domain.ScheduleReading{Samples: []string{"a  b\u200b"}}}

	text, err := domain.FrameScheduleRun(s, run, func() string { return "MARK" })

	require.NoError(t, err)
	require.Contains(t, text, "Scheduled: Weekly  report\n")
	require.Contains(t, text, "\n"+instructions+"<U+202E><U+00A0><U+001B>\n")
	require.NotContains(t, text, "<U+0020>")
}
