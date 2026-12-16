package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func santiago(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skipf("the host has no zone database for America/Santiago: %v", err)
	}
	return loc
}

func tod(t *testing.T, hour, minute int) domain.TimeOfDay {
	t.Helper()
	v, err := domain.NewTimeOfDay(hour*60 + minute)
	require.NoError(t, err)
	return v
}

func quiet(t *testing.T, fromHour, toHour int) domain.QuietHours {
	t.Helper()
	q, err := domain.NewQuietHours(tod(t, fromHour, 0), tod(t, toHour, 0))
	require.NoError(t, err)
	return q
}

func utc(day, hour, minute int) time.Time {
	return time.Date(2026, time.November, day, hour, minute, 0, 0, time.UTC)
}

func TestNextStandup_TheSlotTheQuietHoursAndTheLastStandupDecideWhenItIsDue(t *testing.T) {
	nine := domain.StandupAt(tod(t, 9, 0))
	none := domain.QuietHours{}
	tests := []struct {
		name  string
		now   time.Time
		slot  domain.StandupSlot
		quiet domain.QuietHours
		last  time.Time
		want  time.Time
	}{
		{"before the slot with none written waits for the slot", utc(27, 7, 0), nine, none, time.Time{}, utc(27, 9, 0)},
		{"after the slot with none written is due now", utc(27, 14, 5), nine, none, time.Time{}, utc(27, 14, 5)},
		{"a minute after the slot is due now", utc(27, 9, 1), nine, none, utc(26, 9, 0), utc(27, 9, 1)},
		{"after the slot with today's written waits for tomorrow", utc(27, 14, 5), nine, none, utc(27, 9, 0), utc(28, 9, 0)},
		{"a standup the owner asked for before the slot takes the day", utc(27, 8, 0), nine, none, utc(27, 7, 59), utc(28, 9, 0)},
		{"yesterday's standup leaves today's slot", utc(27, 7, 0), nine, none, utc(26, 20, 0), utc(27, 9, 0)},
		{"the last day of a month rolls into the next", time.Date(2026, time.November, 30, 14, 0, 0, 0, time.UTC), nine, none, time.Date(2026, time.November, 30, 9, 0, 0, 0, time.UTC), time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)},
		{"a slot inside quiet hours moves to where they end", utc(27, 6, 0), domain.StandupAt(tod(t, 9, 0)), quiet(t, 8, 10), time.Time{}, utc(27, 10, 0)},
		{"a slot at the start of quiet hours is inside them", utc(27, 6, 0), domain.StandupAt(tod(t, 8, 0)), quiet(t, 8, 10), time.Time{}, utc(27, 10, 0)},
		{"a slot at the end of quiet hours is outside them", utc(27, 6, 0), domain.StandupAt(tod(t, 10, 0)), quiet(t, 8, 10), time.Time{}, utc(27, 10, 0)},
		{"quiet hours across midnight move an early slot to the same morning", utc(27, 3, 0), domain.StandupAt(tod(t, 6, 0)), quiet(t, 22, 7), time.Time{}, utc(27, 7, 0)},
		{"a late slot in quiet hours across midnight is due where they end on its own date", utc(27, 5, 0), domain.StandupAt(tod(t, 23, 0)), quiet(t, 22, 7), time.Time{}, utc(27, 7, 0)},
		{"a late slot in quiet hours across midnight is a catch-up once that morning has come", utc(27, 8, 0), domain.StandupAt(tod(t, 23, 0)), quiet(t, 22, 7), time.Time{}, utc(27, 8, 0)},
		{"a late slot in quiet hours across midnight waits for tomorrow's morning once today's is written", utc(27, 23, 30), domain.StandupAt(tod(t, 23, 0)), quiet(t, 22, 7), utc(27, 7, 0), utc(28, 7, 0)},
		{"a late slot at the very start of quiet hours across midnight", utc(27, 21, 0), domain.StandupAt(tod(t, 22, 0)), quiet(t, 22, 7), utc(27, 7, 0), utc(28, 7, 0)},
		{"a slot outside quiet hours across midnight stays", utc(27, 8, 0), nine, quiet(t, 22, 7), time.Time{}, utc(27, 9, 0)},
		{"a slot that passed while quiet hours run waits for them to end", utc(27, 23, 30), nine, quiet(t, 22, 7), time.Time{}, utc(28, 7, 0)},
		{"a slot that passed in the small hours waits for the same morning", utc(28, 3, 0), nine, quiet(t, 22, 7), utc(27, 9, 0), utc(28, 9, 0)},
		{"a day pushed past midnight by quiet hours keeps no backlog", utc(28, 7, 0), nine, quiet(t, 22, 7), time.Time{}, utc(28, 9, 0)},
		{"quiet hours ending after the slot postpone the slot", utc(27, 5, 0), nine, quiet(t, 22, 11), time.Time{}, utc(27, 11, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, scheduled := domain.NextStandup(tt.now, tt.slot, tt.quiet, time.UTC, tt.last)

			require.True(t, scheduled)
			require.True(t, tt.want.Equal(got), "want %s got %s", tt.want, got)
		})
	}
}

func TestNextStandup_OffNeverSchedulesAnything(t *testing.T) {
	_, scheduled := domain.NextStandup(utc(27, 9, 0), domain.StandupOff, quiet(t, 22, 7), time.UTC, time.Time{})

	require.False(t, scheduled)
	require.False(t, domain.StandupOff.On())
}

func TestNextStandup_TheDayIsTheDayOnTheClockOfTheLocationNotInUTC(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, time.November, 27, 23, 0, 0, 0, loc)
	lastWritten := time.Date(2026, time.November, 27, 9, 0, 0, 0, loc)

	got, scheduled := domain.NextStandup(now, domain.StandupAt(tod(t, 9, 0)), domain.QuietHours{}, loc, lastWritten)

	require.True(t, scheduled)
	require.True(t, time.Date(2026, time.November, 28, 9, 0, 0, 0, loc).Equal(got), "got %s", got)
	require.Equal(t, loc, got.Location())
}

func TestNextStandup_ADayWhereTheClocksJumpAtMidnightHasNoMidnightSoTheSlotIsTheFirstMinuteAfterTheGap(t *testing.T) {
	loc := santiago(t)
	midnight := domain.StandupAt(tod(t, 0, 0))
	evening := time.Date(2026, time.September, 5, 20, 0, 0, 0, loc)
	writtenToday := time.Date(2026, time.September, 5, 0, 0, 0, 0, loc)

	got, scheduled := domain.NextStandup(evening, midnight, domain.QuietHours{}, loc, writtenToday)

	require.True(t, scheduled)
	require.True(t, time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC).Equal(got), "got %s", got.UTC())
	require.Equal(t, "2026-09-06 01:00", got.Format("2006-01-02 15:04"))
	require.Equal(t, 1, got.Hour(), "the first minute after the gap, local time")
}

func TestNextStandup_ASlotInsideTheGapIsTheEndOfTheGapAndNotTheSlotShiftedByTheGap(t *testing.T) {
	loc := santiago(t)
	evening := time.Date(2026, time.September, 5, 20, 0, 0, 0, loc)
	writtenToday := time.Date(2026, time.September, 5, 0, 0, 0, 0, loc)

	got, _ := domain.NextStandup(evening, domain.StandupAt(tod(t, 0, 30)), domain.QuietHours{}, loc, writtenToday)

	require.True(t, time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC).Equal(got), "got %s", got.UTC())
	require.Equal(t, "01:00", got.Format("15:04"))
}

func TestNextStandup_AMidnightSlotOnAnOrdinaryDayIsMidnight(t *testing.T) {
	loc := santiago(t)
	evening := time.Date(2026, time.September, 6, 20, 0, 0, 0, loc)
	writtenToday := time.Date(2026, time.September, 6, 1, 0, 0, 0, loc)

	got, _ := domain.NextStandup(evening, domain.StandupAt(tod(t, 0, 0)), domain.QuietHours{}, loc, writtenToday)

	require.Equal(t, "2026-09-07 00:00", got.Format("2006-01-02 15:04"))
}

func TestNextStandup_AMinuteBeforeTheGapEndsTheSlotIsTheEndOfTheGapAndAtTheEndItIsDueNow(t *testing.T) {
	loc := santiago(t)
	midnight := domain.StandupAt(tod(t, 0, 0))
	gapEnds := time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC)
	writtenYesterday := time.Date(2026, time.September, 5, 0, 0, 0, 0, loc)

	early, _ := domain.NextStandup(gapEnds.Add(-time.Minute), midnight, domain.QuietHours{}, loc, writtenYesterday)
	atEnd, _ := domain.NextStandup(gapEnds, midnight, domain.QuietHours{}, loc, writtenYesterday)

	require.True(t, gapEnds.Equal(early), "got %s", early.UTC())
	require.True(t, gapEnds.Equal(atEnd), "got %s", atEnd.UTC())
}

func TestNextStandup_QuietHoursThatEndInsideTheMidnightGapEndAtTheFirstMinuteAfterIt(t *testing.T) {
	loc := santiago(t)
	now := time.Date(2026, time.September, 5, 23, 0, 0, 0, loc)

	got, scheduled := domain.NextStandup(now, domain.StandupAt(tod(t, 22, 0)), quiet(t, 20, 0), loc, time.Date(2026, time.September, 5, 7, 0, 0, 0, loc))

	require.True(t, scheduled)
	require.True(t, time.Date(2026, time.September, 6, 4, 0, 0, 0, time.UTC).Equal(got), "got %s", got.UTC())
}

func TestNextStandup_ASlotInTheRepeatedHourOfTheFallBackIsTheFirstTimeItHappens(t *testing.T) {
	loc := santiago(t)
	slot := domain.StandupAt(tod(t, 23, 30))
	afternoon := time.Date(2026, time.April, 4, 12, 0, 0, 0, loc)
	firstTime := time.Date(2026, time.April, 5, 2, 30, 0, 0, time.UTC)
	secondTime := time.Date(2026, time.April, 5, 3, 30, 0, 0, time.UTC)

	got, scheduled := domain.NextStandup(afternoon, slot, domain.QuietHours{}, loc, time.Time{})

	require.True(t, scheduled)
	require.True(t, firstTime.Equal(got), "got %s", got.UTC())
	require.Equal(t, "23:30", got.Format("15:04"))
	require.Equal(t, "23:30", secondTime.In(loc).Format("15:04"), "the fixture: the same minute really repeats")

	again, _ := domain.NextStandup(secondTime, slot, domain.QuietHours{}, loc, firstTime)
	require.True(t, time.Date(2026, time.April, 5, 23, 30, 0, 0, loc).Equal(again), "after the first, the second pass of the minute is the same day and waits for tomorrow, got %s", again)
}

func TestTimeOfDay_RefusesWhatIsNotInsideOneDay(t *testing.T) {
	for _, minutes := range []int{-1, 1440, 100000} {
		_, err := domain.NewTimeOfDay(minutes)
		require.ErrorIs(t, err, domain.ErrInvalid, "%d", minutes)
	}
	last, err := domain.NewTimeOfDay(1439)
	require.NoError(t, err)
	require.Equal(t, "23:59", last.String())
	require.Equal(t, 1439, last.Minutes())
}

func TestQuietHours_AnEmptyWindowIsRefusedAndEdgesAreHalfOpen(t *testing.T) {
	_, err := domain.NewQuietHours(tod(t, 8, 0), tod(t, 8, 0))
	require.ErrorIs(t, err, domain.ErrInvalid)

	q := quiet(t, 22, 7)
	require.True(t, q.Contains(tod(t, 22, 0)))
	require.True(t, q.Contains(tod(t, 23, 59)))
	require.True(t, q.Contains(tod(t, 0, 0)))
	require.True(t, q.Contains(tod(t, 6, 59)))
	require.False(t, q.Contains(tod(t, 7, 0)))
	require.False(t, q.Contains(tod(t, 21, 59)))
	require.False(t, domain.QuietHours{}.Contains(tod(t, 3, 0)))
}
