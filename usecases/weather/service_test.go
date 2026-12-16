package weather_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/weather"
)

type memoryStore struct {
	query domain.WeatherQuery
	set   bool
}

func (m *memoryStore) Load(context.Context) (domain.WeatherQuery, bool, error) {
	return m.query, m.set, nil
}
func (m *memoryStore) Save(_ context.Context, q domain.WeatherQuery) error {
	m.query, m.set = q, true
	return nil
}
func (m *memoryStore) Clear(context.Context) error {
	m.query, m.set = domain.WeatherQuery{}, false
	return nil
}

type fakeSource struct {
	calls   int
	asked   []string
	outside domain.WeatherOutside
	err     error
}

func (f *fakeSource) Current(_ context.Context, q domain.WeatherQuery) (domain.WeatherOutside, error) {
	f.calls++
	f.asked = append(f.asked, q.String())
	return f.outside, f.err
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func newService(source *fakeSource) (*weather.Service, *clock) {
	c := &clock{at: time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)}
	return weather.New(&memoryStore{}, source, c.now), c
}

func TestOutside_UnsetNeverAsksTheSource(t *testing.T) {
	source := &fakeSource{}
	service, _ := newService(source)
	report, err := service.Outside(t.Context())
	require.NoError(t, err)
	require.False(t, report.Set)
	require.Nil(t, report.Outside)
	require.Zero(t, source.calls)
}

func TestOutside_CachesForThirtyMinutesAndAsksAgainAfterwards(t *testing.T) {
	source := &fakeSource{outside: domain.WeatherOutside{Kind: domain.WeatherRain, Celsius: 14, Place: "Santiago, Chile"}}
	service, clock := newService(source)
	_, err := service.Set(t.Context(), "Santiago")
	require.NoError(t, err)

	for range 3 {
		report, err := service.Outside(t.Context())
		require.NoError(t, err)
		require.True(t, report.Set)
		require.Equal(t, domain.WeatherRain, report.Outside.Kind)
	}
	require.Equal(t, 1, source.calls)

	clock.at = clock.at.Add(weather.FreshFor + time.Second)
	_, err = service.Outside(t.Context())
	require.NoError(t, err)
	require.Equal(t, 2, source.calls)
}

func TestOutside_AFailedLookupShowsNothingAndWaitsFiveMinutes(t *testing.T) {
	source := &fakeSource{err: errors.New("offline")}
	service, clock := newService(source)
	_, err := service.Set(t.Context(), "Santiago")
	require.NoError(t, err)

	report, err := service.Outside(t.Context())
	require.NoError(t, err)
	require.True(t, report.Set)
	require.Nil(t, report.Outside)

	_, _ = service.Outside(t.Context())
	require.Equal(t, 1, source.calls)

	clock.at = clock.at.Add(weather.FailedFor + time.Second)
	source.err = nil
	source.outside = domain.WeatherOutside{Kind: domain.WeatherClear, Celsius: 20}
	report, err = service.Outside(t.Context())
	require.NoError(t, err)
	require.Equal(t, domain.WeatherClear, report.Outside.Kind)
}

func TestSet_ChangingThePlaceDropsTheCacheAndClearingTurnsItOff(t *testing.T) {
	source := &fakeSource{outside: domain.WeatherOutside{Kind: domain.WeatherSnow}}
	service, _ := newService(source)
	_, _ = service.Set(t.Context(), "Oslo")
	_, _ = service.Outside(t.Context())
	_, _ = service.Set(t.Context(), "Bergen")
	_, _ = service.Outside(t.Context())
	require.Equal(t, []string{"Oslo", "Bergen"}, source.asked)

	_, err := service.Set(t.Context(), "")
	require.NoError(t, err)
	report, err := service.Outside(t.Context())
	require.NoError(t, err)
	require.False(t, report.Set)
	require.Equal(t, 2, source.calls)
}

func TestSet_RefusesAPlaceTheDomainRefuses(t *testing.T) {
	service, _ := newService(&fakeSource{})
	_, err := service.Set(t.Context(), "95, 10")
	require.Error(t, err)
}
