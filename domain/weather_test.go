package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func TestWeatherKindOfCode_MapsEveryWMOCodeToTheClosedSet(t *testing.T) {
	cases := map[int]domain.WeatherKind{
		0: domain.WeatherClear, 1: domain.WeatherClear, 2: domain.WeatherPartlyCloudy, 3: domain.WeatherCloudy,
		45: domain.WeatherFog, 48: domain.WeatherFog,
		51: domain.WeatherRain, 55: domain.WeatherRain, 57: domain.WeatherRain, 61: domain.WeatherRain, 65: domain.WeatherRain, 67: domain.WeatherRain, 80: domain.WeatherRain, 82: domain.WeatherRain,
		71: domain.WeatherSnow, 75: domain.WeatherSnow, 77: domain.WeatherSnow, 85: domain.WeatherSnow, 86: domain.WeatherSnow,
		95: domain.WeatherStorm, 96: domain.WeatherStorm, 99: domain.WeatherStorm,
	}
	for code, want := range cases {
		got, ok := domain.WeatherKindOfCode(code)
		require.Truef(t, ok, "code %d", code)
		require.Equalf(t, want, got, "code %d", code)
	}
	for _, code := range []int{-1, 4, 44, 100, 1000} {
		_, ok := domain.WeatherKindOfCode(code)
		require.Falsef(t, ok, "code %d", code)
	}
}

func TestParseWeatherQuery(t *testing.T) {
	city, err := domain.ParseWeatherQuery("  Santiago,   Chile ")
	require.NoError(t, err)
	require.Equal(t, "Santiago, Chile", city.String())
	_, _, point := city.Coordinates()
	require.False(t, point)

	for _, text := range []string{"-33.45, -70.66", "-33.45 -70.66"} {
		at, err := domain.ParseWeatherQuery(text)
		require.NoError(t, err)
		lat, lon, ok := at.Coordinates()
		require.True(t, ok)
		require.InDelta(t, -33.45, lat, 1e-9)
		require.InDelta(t, -70.66, lon, 1e-9)
	}

	for _, bad := range []string{"", "   ", "91, 0", "0, 181", "Par\x00is", "Par‮is"} {
		_, err := domain.ParseWeatherQuery(bad)
		require.Errorf(t, err, "%q", bad)
	}
	long := make([]rune, 81)
	for i := range long {
		long[i] = 'a'
	}
	_, err = domain.ParseWeatherQuery(string(long))
	require.Error(t, err)
}
