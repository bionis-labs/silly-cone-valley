package bridges

import (
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/openmeteo"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
	"github.com/bionis-labs/silly-cone-valley/usecases/weather"
)

func newWeather(cfg config.Config, now func() time.Time, logger *slog.Logger, fetcher *webfetch.Fetcher) *weather.Service {
	return weather.New(prefsfile.NewWeather(cfg.WeatherPath(), now, logger), openmeteo.New(fetcher), now)
}
