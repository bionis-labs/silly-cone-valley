package domain

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

type WeatherKind string

const (
	WeatherClear        WeatherKind = "clear"
	WeatherPartlyCloudy WeatherKind = "partly_cloudy"
	WeatherCloudy       WeatherKind = "cloudy"
	WeatherRain         WeatherKind = "rain"
	WeatherStorm        WeatherKind = "storm"
	WeatherSnow         WeatherKind = "snow"
	WeatherFog          WeatherKind = "fog"
)

const (
	maxWeatherQueryRunes = 80
	maxLatitude          = 90
	maxLongitude         = 180
)

var weatherCodes = map[int]WeatherKind{
	0: WeatherClear, 1: WeatherClear, 2: WeatherPartlyCloudy, 3: WeatherCloudy,
	45: WeatherFog, 48: WeatherFog,
	51: WeatherRain, 53: WeatherRain, 55: WeatherRain, 56: WeatherRain, 57: WeatherRain,
	61: WeatherRain, 63: WeatherRain, 65: WeatherRain, 66: WeatherRain, 67: WeatherRain,
	71: WeatherSnow, 73: WeatherSnow, 75: WeatherSnow, 77: WeatherSnow,
	80: WeatherRain, 81: WeatherRain, 82: WeatherRain,
	85: WeatherSnow, 86: WeatherSnow,
	95: WeatherStorm, 96: WeatherStorm, 99: WeatherStorm,
}

func WeatherKindOfCode(code int) (WeatherKind, bool) {
	kind, ok := weatherCodes[code]
	return kind, ok
}

type WeatherOutside struct {
	Kind    WeatherKind
	Celsius int
	Place   string
}

type WeatherQuery struct {
	text     string
	lat, lon float64
	point    bool
}

func ParseWeatherQuery(s string) (WeatherQuery, error) {
	text := strings.Join(strings.Fields(s), " ")
	switch {
	case text == "":
		return WeatherQuery{}, invalid("place", "a city or a latitude and longitude is required")
	case len([]rune(text)) > maxWeatherQueryRunes:
		return WeatherQuery{}, invalid("place", fmt.Sprintf("is longer than %d characters", maxWeatherQueryRunes))
	case strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Co, r)
	}):
		return WeatherQuery{}, invalid("place", "has a control or hidden character")
	}
	if lat, lon, ok := coordinatesOf(text); ok {
		if lat < -maxLatitude || lat > maxLatitude || lon < -maxLongitude || lon > maxLongitude {
			return WeatherQuery{}, invalid("place", "a latitude is between -90 and 90 and a longitude between -180 and 180")
		}
		return WeatherQuery{text: text, lat: lat, lon: lon, point: true}, nil
	}
	return WeatherQuery{text: text}, nil
}

func coordinatesOf(text string) (lat, lon float64, ok bool) {
	a, b, found := strings.Cut(text, ",")
	if !found {
		fields := strings.Fields(text)
		if len(fields) != 2 {
			return 0, 0, false
		}
		a, b = fields[0], fields[1]
	}
	lat, errLat := strconv.ParseFloat(strings.TrimSpace(a), 64)
	lon, errLon := strconv.ParseFloat(strings.TrimSpace(b), 64)
	return lat, lon, errLat == nil && errLon == nil
}

func (q WeatherQuery) String() string { return q.text }

func (q WeatherQuery) Coordinates() (lat, lon float64, ok bool) { return q.lat, q.lon, q.point }
