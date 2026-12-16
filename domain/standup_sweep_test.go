package domain_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func wallOf(t *testing.T, instant time.Time) domain.TimeOfDay {
	t.Helper()
	return tod(t, instant.Hour(), instant.Minute())
}

func simulate(t *testing.T, loc *time.Location, begin time.Time, minutes, step int, slot domain.StandupSlot, quiet domain.QuietHours, onWrite func(now time.Time)) {
	t.Helper()
	var last time.Time
	end := begin.Add(time.Duration(minutes) * time.Minute)
	for now := begin.In(loc); now.Before(end); {
		got, scheduled := domain.NextStandup(now, slot, quiet, loc, last)
		require.True(t, scheduled)
		wake := time.Duration(step) * time.Minute
		if got.After(now) {
			now = now.Add(min(wake, got.Sub(now)))
			continue
		}
		onWrite(now)
		last = now
		now = now.Add(wake)
	}
}

func TestNextStandup_ALateSlotInsideQuietHoursAcrossMidnightIsDueEveryMorningWhenTheyEnd(t *testing.T) {
	var wrote []time.Time

	simulate(t, time.UTC, utc(27, 0, 0), 3*24*60, 1, domain.StandupAt(tod(t, 23, 0)), quiet(t, 22, 7), func(now time.Time) { wrote = append(wrote, now) })

	require.Equal(t, []time.Time{utc(27, 7, 0), utc(28, 7, 0), utc(29, 7, 0)}, wrote)
}

func TestNextStandup_EveryMinuteOfThreeDaysForEverySlotAcrossAQuietWindowThatCrossesMidnightWritesOncePerDayOutsideIt(t *testing.T) {
	window := quiet(t, 22, 7)
	for hour := range 24 {
		var wrote []time.Time
		simulate(t, time.UTC, utc(27, 0, 0), 3*24*60, 1, domain.StandupAt(tod(t, hour, 0)), window, func(now time.Time) { wrote = append(wrote, now) })

		require.Len(t, wrote, 3, "slot %02d:00", hour)
		for i, at := range wrote {
			require.Equal(t, 27+i, at.Day(), "slot %02d:00", hour)
			require.False(t, window.Contains(wallOf(t, at)), "slot %02d:00 wrote at %s", hour, at)
		}
	}
}

func nearAClockChange(instant time.Time) bool {
	start, _ := instant.ZoneBounds()
	return !start.IsZero() && instant.Sub(start) < 3*time.Hour
}

func sweepStarts(t *testing.T, loc *time.Location) []time.Time {
	t.Helper()
	starts := []time.Time{time.Date(2026, time.June, 10, 0, 0, 0, 0, loc)}
	from := time.Date(2011, time.January, 1, 0, 0, 0, 0, time.UTC)
	for at := from; ; {
		_, end := at.In(loc).ZoneBounds()
		if end.IsZero() || end.After(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)) {
			break
		}
		if end.Year() == 2011 || end.Year() == 2026 {
			starts = append(starts, end.Add(-4*24*time.Hour))
		}
		at = end
	}
	return starts
}

func sweepCases(t *testing.T, r *rand.Rand) []struct {
	slot  domain.StandupSlot
	quiet domain.QuietHours
	text  string
} {
	t.Helper()
	type one = struct {
		slot  domain.StandupSlot
		quiet domain.QuietHours
		text  string
	}
	cases := []one{
		{domain.StandupAt(tod(t, 23, 0)), quiet(t, 22, 7), "23:00 in 22:00-07:00"},
		{domain.StandupAt(tod(t, 9, 0)), domain.QuietHours{}, "09:00 in none"},
		{domain.StandupAt(tod(t, 3, 0)), quiet(t, 22, 8), "03:00 in 22:00-08:00"},
	}
	for range 8 {
		slot := r.IntN(1440)
		from, to := r.IntN(1440), r.IntN(1440)
		for from == to {
			to = r.IntN(1440)
		}
		q, err := domain.NewQuietHours(tod(t, from/60, from%60), tod(t, to/60, to%60))
		require.NoError(t, err)
		cases = append(cases, one{domain.StandupAt(tod(t, slot/60, slot%60)), q, fmt.Sprintf("%02d:%02d in %02d:%02d-%02d:%02d", slot/60, slot%60, from/60, from%60, to/60, to%60)})
	}
	return cases
}

func TestNextStandup_NineDaysInSixZonesNeverWriteInQuietHoursNeverTwiceADateAndNeverSkipADate(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	zones := []string{"America/Santiago", "Europe/London", "Australia/Lord_Howe", "Pacific/Apia", "Asia/Kolkata", "UTC"}
	for _, name := range zones {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Logf("skipping %s: the host has no zone database for it: %v", name, err)
			continue
		}
		for _, base := range sweepStarts(t, loc) {
			for _, c := range sweepCases(t, r) {
				begin := base.Add(time.Duration(r.IntN(1440)) * time.Minute).In(loc)
				perDate := map[string]int{}
				simulate(t, loc, begin, 9*1440, 1, c.slot, c.quiet, func(now time.Time) {
					date := now.Format("2006-01-02")
					perDate[date]++
					where := fmt.Sprintf("%s begin=%s %s wrote=%s", name, begin.Format(time.RFC3339), c.text, now.Format(time.RFC3339))
					if !nearAClockChange(now) {
						require.False(t, c.quiet.Contains(wallOf(t, now)), "written inside quiet hours: %s", where)
					}
					require.Equal(t, 1, perDate[date], "two on one date: %s", where)
				})
				for day := begin.Add(36 * time.Hour); day.Before(begin.Add(8 * 24 * time.Hour)); day = day.Add(24 * time.Hour) {
					date := day.In(loc).Format("2006-01-02")
					require.NotZero(t, perDate[date], "a date with no standup: %s begin=%s %s date=%s writes=%v", name, begin.Format(time.RFC3339), c.text, date, perDate)
				}
			}
		}
	}
}

func TestNextStandup_TheZoneOfNowAndOfTheLastStandupAreReadInTheLocationsCalendar(t *testing.T) {
	loc := santiago(t)
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Skipf("the host has no zone database for Asia/Tokyo: %v", err)
	}
	nine := domain.StandupAt(tod(t, 9, 0))
	lateInSantiago := time.Date(2026, time.November, 28, 2, 0, 0, 0, time.UTC)

	yesterdaysStandup, _ := domain.NextStandup(lateInSantiago, nine, domain.QuietHours{}, loc, time.Date(2026, time.November, 26, 12, 0, 0, 0, loc))
	todaysInTokyoDate, _ := domain.NextStandup(lateInSantiago, nine, domain.QuietHours{}, loc, time.Date(2026, time.November, 28, 8, 0, 0, 0, tokyo))

	require.True(t, lateInSantiago.Equal(yesterdaysStandup), "23:00 on the 27th in Santiago, after the slot, with none today: due now, got %s", yesterdaysStandup.UTC())
	require.True(t, time.Date(2026, time.November, 28, 9, 0, 0, 0, loc).Equal(todaysInTokyoDate), "a standup written at 20:00 on the 27th in Santiago is on the 28th in Tokyo and today in Santiago, got %s", todaysInTokyoDate.In(loc))
}
