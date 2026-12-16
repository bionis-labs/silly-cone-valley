package openmeteo

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const (
	GeocodingHost = "geocoding-api.open-meteo.com"
	ForecastHost  = "api.open-meteo.com"
	maxBytes      = 64 << 10
)

var hosts = []string{GeocodingHost, ForecastHost}

type Downloader interface {
	Download(ctx context.Context, address domain.WebAddress, limit int, hosts []string) (domain.WebDownload, error)
}

type Client struct{ fetch Downloader }

func New(fetch Downloader) *Client { return &Client{fetch: fetch} }

type geocodeDTO struct {
	Results []struct {
		Name      string  `json:"name"`
		Country   string  `json:"country"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"results"`
}

type forecastDTO struct {
	Current struct {
		Temperature float64 `json:"temperature_2m"`
		Code        int     `json:"weather_code"`
	} `json:"current"`
}

func (c *Client) Current(ctx context.Context, query domain.WeatherQuery) (domain.WeatherOutside, error) {
	lat, lon, place := 0.0, 0.0, query.String()
	if at, on, ok := query.Coordinates(); ok {
		lat, lon = at, on
	} else {
		var found geocodeDTO
		address := "https://" + GeocodingHost + "/v1/search?" + url.Values{"name": {query.String()}, "count": {"1"}, "language": {"en"}, "format": {"json"}}.Encode()
		if err := c.get(ctx, address, &found); err != nil {
			return domain.WeatherOutside{}, err
		}
		if len(found.Results) == 0 {
			return domain.WeatherOutside{}, errors.New("openmeteo: no place of that name")
		}
		first := found.Results[0]
		lat, lon, place = first.Latitude, first.Longitude, first.Name
	}
	var forecast forecastDTO
	address := "https://" + ForecastHost + "/v1/forecast?" + url.Values{
		"latitude": {strconv.FormatFloat(lat, 'f', 4, 64)}, "longitude": {strconv.FormatFloat(lon, 'f', 4, 64)},
		"current": {"temperature_2m,weather_code"}, "timezone": {"auto"},
	}.Encode()
	if err := c.get(ctx, address, &forecast); err != nil {
		return domain.WeatherOutside{}, err
	}
	kind, ok := domain.WeatherKindOfCode(forecast.Current.Code)
	if !ok {
		return domain.WeatherOutside{}, fmt.Errorf("openmeteo: unknown weather code %d", forecast.Current.Code)
	}
	return domain.WeatherOutside{Kind: kind, Celsius: roundHalfAway(forecast.Current.Temperature), Place: place}, nil
}

func (c *Client) get(ctx context.Context, address string, into any) error {
	web, err := domain.ParseWebAddress(address)
	if err != nil {
		return fmt.Errorf("openmeteo: address: %w", err)
	}
	download, err := c.fetch.Download(ctx, web, maxBytes, hosts)
	if err != nil {
		return fmt.Errorf("openmeteo: %w", err)
	}
	if !domain.OpensPage(download.Status) {
		return fmt.Errorf("openmeteo: answered %d", download.Status)
	}
	if err := json.Unmarshal(download.Data, into); err != nil {
		return fmt.Errorf("openmeteo: read answer: %w", err)
	}
	return nil
}

func roundHalfAway(v float64) int {
	if v < 0 {
		return -int(-v + 0.5)
	}
	return int(v + 0.5)
}
