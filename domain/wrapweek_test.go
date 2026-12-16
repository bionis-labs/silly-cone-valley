package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestWeekOf_RunsMondayToSundayInTheZone(t *testing.T) {
	zone := santiago(t)
	cases := map[string]struct {
		at       time.Time
		wantKey  string
		wantFrom string
	}{
		"a Monday":                          {time.Date(2026, 12, 7, 15, 0, 0, 0, zone), "2026-W50", "2026-12-07"},
		"a Sunday":                          {time.Date(2026, 12, 13, 23, 59, 0, 0, zone), "2026-W50", "2026-12-07"},
		"the next Monday's first minute":    {time.Date(2026, 12, 14, 0, 0, 0, 0, zone), "2026-W51", "2026-12-14"},
		"a week that crosses the month":     {time.Date(2026, 12, 1, 10, 0, 0, 0, zone), "2026-W49", "2026-11-30"},
		"a week that crosses the year":      {time.Date(2027, 1, 2, 10, 0, 0, 0, zone), "2026-W53", "2026-12-28"},
		"the first week of the new year":    {time.Date(2027, 1, 4, 10, 0, 0, 0, zone), "2027-W01", "2027-01-04"},
		"late Sunday there, Monday in UTC":  {time.Date(2026, 12, 14, 1, 30, 0, 0, time.UTC), "2026-W50", "2026-12-07"},
		"early Monday there, Sunday in UTC": {time.Date(2026, 12, 14, 3, 30, 0, 0, time.UTC), "2026-W51", "2026-12-14"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			week := domain.WeekOf(c.at, zone)

			require.Equal(t, c.wantKey, week.Key())
			require.Equal(t, c.wantFrom, week.Start().Format(time.DateOnly))
			require.True(t, week.Contains(c.at))
		})
	}
}

func TestWeek_TheEndIsTheNextMondaysStartAndNothingBelongsToTwoWeeks(t *testing.T) {
	zone := santiago(t)
	week := domain.WeekOf(time.Date(2026, 12, 9, 9, 0, 0, 0, zone), zone)

	require.Equal(t, week.Plus(1).Start(), week.End())
	require.False(t, week.Contains(week.End()))
	require.True(t, week.Plus(1).Contains(week.End()))
	require.True(t, week.Contains(week.End().Add(-time.Nanosecond)))
	require.Equal(t, 6, week.DayIndex(week.End().Add(-time.Nanosecond)))
	require.Equal(t, 0, week.DayIndex(week.Start()))
}

func TestWeek_ADaylightSavingSwitchInsideTheWeekKeepsSevenCalendarDays(t *testing.T) {
	zone := santiago(t)
	week := domain.WeekOf(time.Date(2026, 9, 8, 12, 0, 0, 0, zone), zone)

	require.Equal(t, "2026-09-07", week.Start().Format(time.DateOnly))
	require.Equal(t, "2026-09-14", week.End().Format(time.DateOnly))
	for i := range 7 {
		require.Equal(t, i, week.DayIndex(week.Day(i)))
	}

	switchWeek := domain.WeekOf(time.Date(2026, 9, 6, 12, 0, 0, 0, zone), zone)
	require.Equal(t, "2026-08-31", switchWeek.Start().Format(time.DateOnly))
	require.Equal(t, 6, switchWeek.DayIndex(time.Date(2026, 9, 6, 12, 0, 0, 0, zone)))
}

func TestParseWeek_AcceptsAWeekKeyOrAnyDateInTheWeek(t *testing.T) {
	zone := santiago(t)
	cases := map[string]string{
		"2026-W50":   "2026-12-07",
		"2026-W53":   "2026-12-28",
		"2027-W01":   "2027-01-04",
		"2026-W01":   "2025-12-29",
		"2026-12-10": "2026-12-07",
		"2026-12-13": "2026-12-07",
		"2027-01-01": "2026-12-28",
	}
	for text, monday := range cases {
		t.Run(text, func(t *testing.T) {
			week, err := domain.ParseWeek(text, zone)

			require.NoError(t, err)
			require.Equal(t, monday, week.Start().Format(time.DateOnly))
		})
	}
}

func TestParseWeek_RefusesWhatIsNotAWeek(t *testing.T) {
	for _, text := range []string{"", "now", "2026-W00", "2026-W54", "2027-W53", "2026-W5", "2026-13-01", "2026-12-32", "26-W50", "2026-Wxx"} {
		t.Run(text, func(t *testing.T) {
			_, err := domain.ParseWeek(text, time.UTC)

			require.Error(t, err)
		})
	}
}

func TestWeekKey_RoundTripsThroughParseWeek(t *testing.T) {
	zone := santiago(t)
	week := domain.WeekOf(time.Date(2026, 12, 31, 12, 0, 0, 0, zone), zone)

	parsed, err := domain.ParseWeek(week.Key(), zone)

	require.NoError(t, err)
	require.Equal(t, week.Start(), parsed.Start())
}
