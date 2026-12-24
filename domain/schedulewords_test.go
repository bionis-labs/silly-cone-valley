package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestScheduleWords_SayWhenItRunsInPlainWords(t *testing.T) {
	cases := map[string]domain.ScheduleInput{
		"Every minute":                                {Every: 1},
		"Every 15 minutes":                            {Every: 15},
		"Every Friday at 16:00":                       {Days: []string{"fri"}, Time: "16:00"},
		"Every Monday and Friday at 09:30":            {Days: []string{"fri", "mon"}, Time: "09:30"},
		"Every Monday, Wednesday and Friday at 09:30": {Days: []string{"mon", "wed", "fri"}, Time: "09:30"},
		"Every weekday at 09:00":                      {Days: []string{"mon", "tue", "wed", "thu", "fri"}, Time: "09:00"},
		"Every day at 08:00":                          {Days: []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}, Time: "08:00"},
	}
	for want, in := range cases {
		in.Name, in.Action, in.Instructions = "n", "tell", "i"
		spec, err := domain.ParseSchedule(in)
		require.NoError(t, err, want)
		require.Equal(t, want, spec.WhenWords())
	}
}

func TestScheduleWords_GiveTheNextRunInTheOwnersTimeOrSayItIsOff(t *testing.T) {
	spec, err := domain.ParseSchedule(domain.ScheduleInput{Name: "n", Days: []string{"fri"}, Time: "16:00", Action: "tell", Instructions: "i"})
	require.NoError(t, err)
	santiago, err := time.LoadLocation("America/Santiago")
	require.NoError(t, err)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, santiago)
	s, _ := domain.NewSchedule("5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b11", spec, domain.ScheduleByOwner, now)

	require.Equal(t, "Every Friday at 16:00, next on Fri 25 Dec at 16:00", s.TimeWords(s.Next(now, santiago), santiago))
	off, _ := s.Switch(false, now)
	require.Equal(t, "Every Friday at 16:00, switched off", off.TimeWords(off.Next(now, santiago), santiago))
}

func TestScheduleWords_DescribeNamesAChangedRepeatModeAndARemovedProject(t *testing.T) {
	in := domain.ScheduleInput{Name: "n", Every: 5, Path: "/s/a.jsonl", Rules: []domain.ScheduleRuleInput{{Measure: "count", Op: ">", Number: 1}}, Action: "tell", Instructions: "i"}
	once, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	require.NotContains(t, once.Describe(""), "It runs")

	in.Repeat, in.Pause = "pause", 1
	paused, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	require.Contains(t, paused.Describe(""), "; After running it skips the next check; then tells the host: i")

	in.Action, in.Repeat, in.Pause, in.Project = "goal", "", 0, "5b0b6a3e-9d8b-4a55-9b1a-1d3f0a1c2b10"
	goal, err := domain.ParseSchedule(in)
	require.NoError(t, err)
	require.Contains(t, goal.Describe(""), "then starts a goal in a project that no longer exists: i")
}
