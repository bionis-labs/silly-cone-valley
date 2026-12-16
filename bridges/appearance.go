package bridges

import (
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/appearance"
)

func newAppearance(cfg config.Config, now func() time.Time, logger *slog.Logger) *appearance.Service {
	return appearance.New(prefsfile.NewAppearance(cfg.AppearancePath(), now, logger))
}
