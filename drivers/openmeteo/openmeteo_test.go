package openmeteo_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/openmeteo"
)

type fakeFetcher struct {
	asked  []string
	hosts  [][]string
	answer map[string]string
	status int
	err    error
}

func (f *fakeFetcher) Download(_ context.Context, address domain.WebAddress, _ int, hosts []string) (domain.WebDownload, error) {
	f.asked = append(f.asked, address.String())
	f.hosts = append(f.hosts, hosts)
	if f.err != nil {
		return domain.WebDownload{}, f.err
	}
	status := f.status
	if status == 0 {
		status = 200
	}
	for prefix, body := range f.answer {
		if strings.HasPrefix(address.String(), prefix) {
			return domain.WebDownload{Final: address, Status: status, Data: []byte(body)}, nil
		}
	}
	return domain.WebDownload{Final: address, Status: 404}, nil
}

func query(t *testing.T, text string) domain.WeatherQuery {
	t.Helper()
	q, err := domain.ParseWeatherQuery(text)
	require.NoError(t, err)
	return q
}

const geocoded = `{"results":[{"name":"Santiago","country":"Chile","latitude":-33.45,"longitude":-70.667,"extra":1}]}`
const current = `{"current":{"temperature_2m":14.5,"weather_code":61,"time":"x"},"latitude":-33.45}`

func TestCurrent_ACityIsGeocodedThenForecastOnTheTwoHostsOnly(t *testing.T) {
	fetch := &fakeFetcher{answer: map[string]string{"https://geocoding-api.open-meteo.com/": geocoded, "https://api.open-meteo.com/": current}}
	outside, err := openmeteo.New(fetch).Current(t.Context(), query(t, "Santiago, Chile"))
	require.NoError(t, err)
	require.Equal(t, domain.WeatherOutside{Kind: domain.WeatherRain, Celsius: 15, Place: "Santiago"}, outside)
	require.Len(t, fetch.asked, 2)
	require.Contains(t, fetch.asked[0], "name=Santiago%2C+Chile")
	require.Contains(t, fetch.asked[1], "latitude=-33.4500")
	for _, hosts := range fetch.hosts {
		require.ElementsMatch(t, []string{openmeteo.GeocodingHost, openmeteo.ForecastHost}, hosts)
	}
}

func TestCurrent_CoordinatesSkipTheGeocoder(t *testing.T) {
	fetch := &fakeFetcher{answer: map[string]string{"https://api.open-meteo.com/": `{"current":{"temperature_2m":-3.4,"weather_code":73}}`}}
	outside, err := openmeteo.New(fetch).Current(t.Context(), query(t, "60.1, 24.9"))
	require.NoError(t, err)
	require.Equal(t, domain.WeatherSnow, outside.Kind)
	require.Equal(t, -3, outside.Celsius)
	require.Len(t, fetch.asked, 1)
}

func TestCurrent_Failures(t *testing.T) {
	cases := map[string]*fakeFetcher{
		"no place":     {answer: map[string]string{"https://geocoding-api.open-meteo.com/": `{}`}},
		"transport":    {err: errors.New("refused")},
		"bad status":   {status: 500, answer: map[string]string{"https://geocoding-api.open-meteo.com/": geocoded}},
		"bad json":     {answer: map[string]string{"https://geocoding-api.open-meteo.com/": "<html>"}},
		"unknown code": {answer: map[string]string{"https://geocoding-api.open-meteo.com/": geocoded, "https://api.open-meteo.com/": `{"current":{"temperature_2m":1,"weather_code":4}}`}},
	}
	for name, fetch := range cases {
		_, err := openmeteo.New(fetch).Current(t.Context(), query(t, "Santiago"))
		require.Errorf(t, err, name)
	}
}
