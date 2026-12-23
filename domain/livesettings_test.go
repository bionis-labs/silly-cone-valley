package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestLiveOverrides_AValueSetInTheFileWinsAndAClearedOneFallsBack(t *testing.T) {
	base := domain.LiveSettings{Models: domain.ModelTable{Fast: domain.ModelSetting{Model: "haiku"}, Deep: domain.ModelSetting{Model: "opus", Explicit: true}}, MaxLive: 3}

	o, err := domain.NewLiveOverrides(map[string]string{"model_fast": "claude-haiku-4-5", "max_live": "0", "breakers": "off"})
	require.NoError(t, err)
	got := o.Apply(base)

	require.Equal(t, domain.ModelSetting{Model: "claude-haiku-4-5", Explicit: true}, got.Models.Fast)
	require.Equal(t, domain.ModelSetting{Model: "opus", Explicit: true}, got.Models.Deep, "a key the file does not hold keeps the base")
	require.Zero(t, got.MaxLive, "0 in the file is no limit, even over a limit from the environment")
	require.True(t, got.NoBreakers)

	cleared, err := o.With(domain.LiveMaxLive, nil)
	require.NoError(t, err)
	require.Equal(t, 3, cleared.Apply(base).MaxLive)
	require.Zero(t, o.Apply(base).MaxLive, "With returns a new value and leaves the old one as it was")
}

func TestLiveOverrides_ValuesAreCheckedAndNormalised(t *testing.T) {
	cases := []struct {
		key  domain.LiveKey
		raw  string
		want string
	}{
		{domain.LiveMaxLive, "8", "8"},
		{domain.LiveMaxLive, "+8", "8"},
		{domain.LiveMaxLive, "0", "0"},
		{domain.LiveBreakers, "on", "on"},
		{domain.LiveChrome, "on", "on"},
		{domain.LiveChrome, "off", "off"},
		{domain.LiveCLIUpdates, "off", "off"},
		{domain.LiveSkillUpdates, "off", "off"},
		{domain.LiveModelDeep, "opus[1m]", "opus[1m]"},
	}
	for _, c := range cases {
		got, err := domain.ParseLiveValue(c.key, c.raw)
		require.NoError(t, err, c.raw)
		require.Equal(t, c.want, got)
	}
	refused := []struct {
		key domain.LiveKey
		raw string
	}{
		{domain.LiveMaxLive, "-1"}, {domain.LiveMaxLive, "four"}, {domain.LiveMaxLive, ""}, {domain.LiveMaxLive, "99999999999999999999"},
		{domain.LiveBreakers, "On"}, {domain.LiveBreakers, "true"}, {domain.LiveBreakers, ""},
		{domain.LiveChrome, "On"}, {domain.LiveChrome, "true"}, {domain.LiveChrome, ""},
		{domain.LiveCLIUpdates, "true"}, {domain.LiveCLIUpdates, ""},
		{domain.LiveSkillUpdates, "true"}, {domain.LiveSkillUpdates, ""},
		{domain.LiveModelFast, "-p"}, {domain.LiveModelFast, "opus 4"}, {domain.LiveModelFast, ""},
	}
	for _, c := range refused {
		_, err := domain.ParseLiveValue(c.key, c.raw)
		require.ErrorIs(t, err, domain.ErrInvalid, "%s %q", c.key, c.raw)
	}
	_, err := domain.ParseLiveKey("model_host")
	require.ErrorIs(t, err, domain.ErrInvalid, "only the live settings can be changed")
	_, err = domain.NewLiveOverrides(map[string]string{"standup_at": "07:00"})
	require.ErrorIs(t, err, domain.ErrInvalid)
	_, err = domain.NewLiveOverrides(map[string]string{"breakers": "maybe"})
	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestLiveOverrides_AChangeIsOneEventAndTheSameValueAgainIsNone(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	var none domain.LiveOverrides

	set, changes, err := none.Change(domain.LiveMaxLive, new("+2"), at)
	require.NoError(t, err)
	require.Equal(t, []domain.SettingsChanged{{Key: domain.LiveMaxLive, To: "2", At: at}}, changes)
	same, again, err := set.Change(domain.LiveMaxLive, new("2"), at)
	require.NoError(t, err)
	require.Empty(t, again, "the same value is not a change")
	require.Equal(t, set, same)
	reset, back, err := set.Change(domain.LiveMaxLive, nil, at)
	require.NoError(t, err)
	require.Equal(t, []domain.SettingsChanged{{Key: domain.LiveMaxLive, From: "2", At: at}}, back)
	_, nothing, err := reset.Change(domain.LiveMaxLive, nil, at)
	require.NoError(t, err)
	require.Empty(t, nothing)
	_, refused, err := none.Change(domain.LiveBreakers, new("maybe"), at)
	require.ErrorIs(t, err, domain.ErrInvalid)
	require.Empty(t, refused)
	require.Equal(t, "settings.changed", domain.SettingsChanged{}.EventName())
}

func TestLiveSettings_ChromeIsOffUntilItIsSetOnAndAResetGoesBack(t *testing.T) {
	key, err := domain.ParseLiveKey("chrome")
	require.NoError(t, err)
	require.Equal(t, domain.LiveChrome, key)
	on, _, err := domain.LiveOverrides{}.Change(domain.LiveChrome, new("on"), teamAt)
	require.NoError(t, err)
	require.False(t, domain.LiveOverrides{}.Apply(domain.LiveSettings{}).Chrome)
	require.True(t, on.Apply(domain.LiveSettings{}).Chrome)
	off, _, err := on.Change(domain.LiveChrome, new("off"), teamAt)
	require.NoError(t, err)
	require.False(t, off.Apply(domain.LiveSettings{Chrome: true}).Chrome)
	reset, _, err := on.Change(domain.LiveChrome, nil, teamAt)
	require.NoError(t, err)
	require.False(t, reset.Apply(domain.LiveSettings{}).Chrome)

	_, keyErr := domain.ParseLiveKey("colour")
	_, valueErr := domain.ParseLiveValue("colour", "on")
	for _, err := range []error{keyErr, valueErr} {
		require.ErrorContains(t, err, "must be model_fast, model_deep, max_live, breakers, chrome, cli_updates, skill_updates or default_runtime")
	}
}

func TestLiveSettings_CLIUpdatesFollowTheSwitchAndAResetGoesBackToTheDefault(t *testing.T) {
	byDefault := domain.LiveSettings{CLIUpdates: true}
	key, err := domain.ParseLiveKey("cli_updates")
	require.NoError(t, err)
	off, _, err := domain.LiveOverrides{}.Change(key, new("off"), teamAt)
	require.NoError(t, err)
	require.False(t, off.Apply(byDefault).CLIUpdates)
	on, _, err := off.Change(key, new("on"), teamAt)
	require.NoError(t, err)
	require.True(t, on.Apply(domain.LiveSettings{}).CLIUpdates)
	reset, _, err := off.Change(key, nil, teamAt)
	require.NoError(t, err)
	require.True(t, reset.Apply(byDefault).CLIUpdates)
}

func TestLiveSettings_SkillUpdatesFollowTheSwitchAndAResetGoesBackToTheDefault(t *testing.T) {
	byDefault := domain.LiveSettings{SkillUpdates: true}
	key, err := domain.ParseLiveKey("skill_updates")
	require.NoError(t, err)
	off, _, err := domain.LiveOverrides{}.Change(key, new("off"), teamAt)
	require.NoError(t, err)
	require.False(t, off.Apply(byDefault).SkillUpdates)
	on, _, err := off.Change(key, new("on"), teamAt)
	require.NoError(t, err)
	require.True(t, on.Apply(domain.LiveSettings{}).SkillUpdates)
	reset, _, err := off.Change(key, nil, teamAt)
	require.NoError(t, err)
	require.True(t, reset.Apply(byDefault).SkillUpdates)
}
