package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestLocalStamp_ShowsTheWallClockOfTheZoneWithItsOffsetNotUTC(t *testing.T) {
	at := time.Date(2026, 12, 3, 12, 31, 5, 0, time.UTC)

	require.Equal(t, "2026-12-03 09:31 -03:00", domain.LocalStamp(at, santiago(t)))
	require.Equal(t, "09:31 -03:00", domain.LocalClock(at, santiago(t)))
	require.Equal(t, "2026-12-03", domain.LocalDate(at, santiago(t)))
}

func TestLocalStamp_FollowsTheDaylightSavingOffsetOnEachSideOfTheSwitch(t *testing.T) {
	zone := santiago(t)
	cases := map[string]struct {
		at   time.Time
		want string
	}{
		"winter, before the clocks go forward":   {time.Date(2026, 9, 6, 3, 59, 0, 0, time.UTC), "2026-09-05 23:59 -04:00"},
		"the first minute after the gap":         {time.Date(2026, 9, 6, 4, 0, 0, 0, time.UTC), "2026-09-06 01:00 -03:00"},
		"summer, before the clocks go back":      {time.Date(2027, 4, 4, 2, 59, 0, 0, time.UTC), "2027-04-03 23:59 -03:00"},
		"the repeated hour shows its own offset": {time.Date(2027, 4, 4, 3, 30, 0, 0, time.UTC), "2027-04-03 23:30 -04:00"},
		"a date that changes only in the zone":   {time.Date(2026, 12, 4, 2, 30, 0, 0, time.UTC), "2026-12-03 23:30 -03:00"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, c.want, domain.LocalStamp(c.at, zone))
		})
	}
	require.Equal(t, "2026-12-03", domain.LocalDate(time.Date(2026, 12, 4, 2, 30, 0, 0, time.UTC), zone))
}

func TestLocalStamp_NoZoneMeansUTCAndSaysSo(t *testing.T) {
	require.Equal(t, "2026-12-03 12:31 +00:00", domain.LocalStamp(time.Date(2026, 12, 3, 12, 31, 0, 0, time.UTC), nil))
}
