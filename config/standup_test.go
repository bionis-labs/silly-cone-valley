package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/config"
)

func TestLoad_TheStandupIsAtNineWithNoQuietHoursByDefault(t *testing.T) {
	cfg, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv"}))

	require.NoError(t, err)
	require.Equal(t, config.Standup{At: 9 * 60}, cfg.Standup)
}

func TestLoad_TheStandupSlotAndTheQuietHoursAreRead(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
		want   config.Standup
	}{
		{"a slot", map[string]string{"SCV_STANDUP_AT": "07:30"}, config.Standup{At: 7*60 + 30}},
		{"midnight", map[string]string{"SCV_STANDUP_AT": "00:00"}, config.Standup{At: 0}},
		{"the last minute", map[string]string{"SCV_STANDUP_AT": "23:59"}, config.Standup{At: 23*60 + 59}},
		{"off", map[string]string{"SCV_STANDUP_AT": "off"}, config.Standup{Off: true, At: 9 * 60}},
		{"quiet hours in one day", map[string]string{"SCV_QUIET_HOURS": "12:00-13:30"}, config.Standup{At: 9 * 60, Quiet: true, QuietFrom: 12 * 60, QuietTo: 13*60 + 30}},
		{"quiet hours across midnight", map[string]string{"SCV_QUIET_HOURS": "22:00-07:00"}, config.Standup{At: 9 * 60, Quiet: true, QuietFrom: 22 * 60, QuietTo: 7 * 60}},
		{"the lede off", map[string]string{"SCV_STANDUP_LEDE": "off"}, config.Standup{At: 9 * 60, NoLede: true}},
		{"the lede on", map[string]string{"SCV_STANDUP_LEDE": "on"}, config.Standup{At: 9 * 60}},
		{"both", map[string]string{"SCV_STANDUP_AT": "off", "SCV_QUIET_HOURS": "23:30-06:15"}, config.Standup{Off: true, At: 9 * 60, Quiet: true, QuietFrom: 23*60 + 30, QuietTo: 6*60 + 15}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.values["SCV_ROOT"] = "/data/scv"

			cfg, err := config.Load(env(tt.values))

			require.NoError(t, err)
			require.Equal(t, tt.want, cfg.Standup)
		})
	}
}

func TestLoad_ABadStandupSlotOrQuietHoursFailsAtLoadNamingTheKey(t *testing.T) {
	slots := []string{"9:00", "09:60", "24:00", "09:0", "0900", "09-00", "nine", "OFF", " 09:00", "09:00 ", "+9:00", "09:00:00", "-1:00", "９９:00"}
	for _, bad := range slots {
		t.Run("slot "+bad, func(t *testing.T) {
			_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_STANDUP_AT": bad}))

			require.ErrorContains(t, err, "SCV_STANDUP_AT")
			require.ErrorContains(t, err, bad)
		})
	}
	windows := []string{"22:00", "22:00-22:00", "22:00-7:00", "22:00-25:00", "22:00 - 07:00", "22:00-07:00-08:00", "-", "off", "22:00–07:00"}
	for _, bad := range windows {
		t.Run("quiet "+bad, func(t *testing.T) {
			_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_QUIET_HOURS": bad}))

			require.ErrorContains(t, err, "SCV_QUIET_HOURS")
		})
	}
}

func TestLoad_BadStandupValuesAreReportedTogetherWithTheOtherProblems(t *testing.T) {
	_, err := config.Load(env(map[string]string{"SCV_ROOT": "relative", "SCV_STANDUP_AT": "soon", "SCV_QUIET_HOURS": "late"}))

	require.ErrorContains(t, err, "SCV_ROOT")
	require.ErrorContains(t, err, "SCV_STANDUP_AT")
	require.ErrorContains(t, err, "SCV_QUIET_HOURS")
}

func TestLoad_ABadStandupLedeSettingFailsAtLoadNamingTheKey(t *testing.T) {
	for _, bad := range []string{"OFF", "true", "0", " off", "off ", "no", "yes"} {
		t.Run(bad, func(t *testing.T) {
			_, err := config.Load(env(map[string]string{"SCV_ROOT": "/data/scv", "SCV_STANDUP_LEDE": bad}))

			require.ErrorContains(t, err, "SCV_STANDUP_LEDE")
			require.ErrorContains(t, err, bad)
		})
	}
}
