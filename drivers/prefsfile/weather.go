package prefsfile

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/weather"
)

type weatherDTO struct {
	Version int    `json:"version"`
	Place   string `json:"place"`
}

type Weather struct{ file file }

var _ weather.Store = (*Weather)(nil)

func NewWeather(path string, now func() time.Time, log *slog.Logger) *Weather {
	return &Weather{file: fileAt(path, "weather", now, log)}
}

func (w *Weather) Load(ctx context.Context) (domain.WeatherQuery, bool, error) {
	data, found, err := w.file.read(ctx)
	if !found || err != nil {
		return domain.WeatherQuery{}, false, err
	}
	var dto weatherDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return domain.WeatherQuery{}, false, w.file.unusable(ctx, "it is not a weather file of this version")
	}
	query, err := domain.ParseWeatherQuery(dto.Place)
	if err != nil {
		return domain.WeatherQuery{}, false, w.file.unusable(ctx, err.Error())
	}
	return query, true, nil
}

func (w *Weather) Save(ctx context.Context, query domain.WeatherQuery) error {
	data, err := json.Marshal(weatherDTO{Version: version, Place: query.String()})
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return w.file.write(ctx, data)
}

func (w *Weather) Clear(ctx context.Context) error { return w.file.remove(ctx) }
