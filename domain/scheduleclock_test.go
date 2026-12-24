package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	require.NoError(t, err)
	return loc
}

func local(t *testing.T, loc *time.Location, stamp string) time.Time {
	t.Helper()
	at, err := time.ParseInLocation("2006-01-02 15:04", stamp, loc)
	require.NoError(t, err)
	return at
}

var everyDay = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

func atTime(t *testing.T, clock string, days []string, saved time.Time) domain.Schedule {
	t.Helper()
	spec := parsed(t, func(in *domain.ScheduleInput) {
		in.Every, in.Time, in.Days = 0, clock, days
		in.Path, in.Rules = "", nil
	})
	s, _ := domain.NewSchedule(scheduleUID, spec, domain.ScheduleByOwner, saved)
	return s
}

func every(t *testing.T, minutes int, saved time.Time) domain.Schedule {
	t.Helper()
	s, _ := domain.NewSchedule(scheduleUID, parsed(t, func(in *domain.ScheduleInput) { in.Every = minutes }), domain.ScheduleByOwner, saved)
	return s
}

func runsBetween(s domain.Schedule, from, to time.Time, step time.Duration, loc *time.Location) []string {
	var ran []string
	for now := from; !now.After(to); now = now.Add(step) {
		if at, _, due := s.Due(now, loc); due {
			ran = append(ran, at.In(loc).Format("01-02 15:04 -07"))
			s, _ = s.Checked(domain.ScheduleReading{}, false, now)
		}
	}
	return ran
}

func TestScheduleClock_AcrossDaylightSaving(t *testing.T) {
	cases := map[string]struct {
		zone, clock, saved, until string
		want                      []string
	}{
		"Santiago skips midnight":  {"America/Santiago", "00:30", "2026-09-05 12:00", "2026-09-07 12:00", []string{"09-06 01:00 -03", "09-07 00:30 -03"}},
		"Santiago repeats 23:30":   {"America/Santiago", "23:30", "2026-04-04 12:00", "2026-04-06 12:00", []string{"04-04 23:30 -03", "04-05 23:30 -04"}},
		"Madrid skips two o'clock": {"Europe/Madrid", "02:30", "2026-03-28 12:00", "2026-03-30 12:00", []string{"03-29 03:00 +02", "03-30 02:30 +02"}},
		"Madrid repeats two":       {"Europe/Madrid", "02:30", "2026-10-24 12:00", "2026-10-26 12:00", []string{"10-25 02:30 +02", "10-26 02:30 +01"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			loc := zone(t, c.zone)
			saved := local(t, loc, c.saved)

			ran := runsBetween(atTime(t, c.clock, everyDay, saved), saved, local(t, loc, c.until), time.Minute, loc)

			require.Equal(t, c.want, ran)
		})
	}
}

func TestScheduleClock_AnySleepGivesOneRunThatSaysHowLateItIs(t *testing.T) {
	loc := zone(t, "America/Santiago")
	saved := local(t, loc, "2026-12-21 12:00")
	s := atTime(t, "16:00", everyDay, saved)
	woke := local(t, loc, "2026-12-24 17:00")

	at, late, due := s.Due(woke, loc)

	require.True(t, due)
	require.Equal(t, local(t, loc, "2026-12-21 16:00"), at.In(loc))
	require.Equal(t, 73*time.Hour, late)
	s, _ = s.Checked(domain.ScheduleReading{}, false, woke)
	_, _, due = s.Due(woke, loc)
	require.False(t, due)
	require.Equal(t, local(t, loc, "2026-12-25 16:00"), s.Next(woke, loc).In(loc))
}

func TestScheduleClock_NeverRunsForATimeBeforeItWasSavedChangedOrSwitchedOn(t *testing.T) {
	loc := zone(t, "Europe/Madrid")
	saved := local(t, loc, "2026-12-21 16:00")
	s := atTime(t, "16:00", everyDay, saved)
	_, _, due := s.Due(saved.Add(time.Hour), loc)
	require.False(t, due, "saved at the very minute it names")

	later := local(t, loc, "2026-12-23 17:00")
	edited, _ := s.Edit(parsed(t, func(in *domain.ScheduleInput) {
		in.Every, in.Time, in.Days, in.Path, in.Rules = 0, "09:00", everyDay, "", nil
	}), domain.ScheduleByOwner, later)
	_, _, due = edited.Due(later, loc)
	require.False(t, due, "edited")

	off, _ := s.Switch(false, saved)
	_, _, due = off.Due(later, loc)
	require.False(t, due, "off")
	require.True(t, off.Next(later, loc).IsZero())
	on, _ := off.Switch(true, later)
	_, _, due = on.Due(later, loc)
	require.False(t, due, "switched on")
}

func TestScheduleClock_AClockSetBackNeverRepeatsARunAtATime(t *testing.T) {
	loc := zone(t, "America/Santiago")
	saved := local(t, loc, "2026-12-21 12:00")
	ran := local(t, loc, "2026-12-21 16:00")
	s, _ := atTime(t, "16:00", everyDay, saved).Checked(domain.ScheduleReading{}, false, ran)

	s, moved := s.Settle(local(t, loc, "2026-12-21 10:00"))

	require.False(t, moved)
	_, _, due := s.Due(local(t, loc, "2026-12-21 16:00"), loc)
	require.False(t, due)
	require.Equal(t, local(t, loc, "2026-12-22 16:00"), s.Next(local(t, loc, "2026-12-21 10:00"), loc).In(loc))
}

func TestScheduleClock_AnIntervalRunsEveryNMinutesAndStartsAgainAfterTheClockIsSetBack(t *testing.T) {
	saved := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	s := every(t, 15, saved)

	require.Equal(t, []string{"12-21 12:15 +00", "12-21 12:30 +00"}, runsBetween(s, saved, saved.Add(40*time.Minute), time.Minute, time.UTC))
	require.Equal(t, saved.Add(15*time.Minute), s.Next(saved, time.UTC))
	require.Equal(t, saved.Add(time.Hour), s.Next(saved.Add(time.Hour), time.UTC), "overdue means now")

	back := saved.Add(-24 * time.Hour)
	s, moved := s.Settle(back)

	require.True(t, moved)
	require.Equal(t, back.Add(15*time.Minute), s.Next(back, time.UTC))
}

func TestScheduleClock_AClockThatWasAYearAheadDoesNotSilenceASchedule(t *testing.T) {
	loc := zone(t, "America/Santiago")
	wrong := local(t, loc, "2027-12-21 16:00")
	now := local(t, loc, "2026-12-21 10:00")
	ran, _ := atTime(t, "16:00", everyDay, wrong.Add(-24*time.Hour)).Checked(domain.ScheduleReading{}, false, wrong)
	cases := map[string]domain.Schedule{"at the run": ran, "at the save": atTime(t, "16:00", everyDay, wrong)}
	for name, s := range cases {
		s, moved := s.Settle(now)

		require.True(t, moved, name)
		require.Equal(t, local(t, loc, "2026-12-21 16:00"), s.Next(now, loc).In(loc), name)
	}
}

func TestScheduleClock_ASlowPassNeverMovesTheClockBackPastAnEdit(t *testing.T) {
	loc := zone(t, "Europe/Madrid")
	started := local(t, loc, "2026-12-21 16:00")
	edit := parsed(t, func(in *domain.ScheduleInput) {
		in.Every, in.Time, in.Days, in.Path, in.Rules = 0, "16:01", everyDay, "", nil
	})
	edited, _ := atTime(t, "16:00", everyDay, started.Add(-time.Hour)).Edit(edit, domain.ScheduleByOwner, started.Add(90*time.Second))

	checked, _ := edited.Checked(domain.ScheduleReading{}, false, started)
	failed := edited.Failed("no", started)

	for name, s := range map[string]domain.Schedule{"checked": checked, "failed": failed} {
		_, _, due := s.Due(started.Add(2*time.Minute), loc)
		require.False(t, due, name)
	}
}

func TestScheduleClock_ALateRunSaysHowManyLaterTimesItSkipped(t *testing.T) {
	saved := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	daily := atTime(t, "16:00", everyDay, saved)

	require.Zero(t, daily.Skipped(saved, time.UTC), "not due")
	require.Zero(t, daily.Skipped(saved.Add(5*time.Hour), time.UTC), "due once")
	require.Equal(t, 3, daily.Skipped(saved.AddDate(0, 0, 3).Add(5*time.Hour), time.UTC))
	require.Equal(t, 3, every(t, 15, saved).Skipped(saved.Add(time.Hour), time.UTC))
}

func TestScheduleClock_OnlyTheNamedDaysRun(t *testing.T) {
	saved := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	s := atTime(t, "16:00", []string{"fri"}, saved)

	require.Equal(t, []string{"12-25 16:00 +00", "01-01 16:00 +00"}, runsBetween(s, saved, saved.AddDate(0, 0, 12), time.Hour, time.UTC))
}
