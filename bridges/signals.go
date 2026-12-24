package bridges

import (
	"context"
	"log/slog"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/signalfile"
)

func newSignals(ctx context.Context, cfg config.Config, logger *slog.Logger) *signalfile.Reader {
	signals := signalfile.New(cfg.SignalsDir(), cfg.SignalCopiesDir())
	if err := signals.Prepare(); err != nil {
		logger.WarnContext(ctx, "bridges: the signals folder could not be made ready", "error", err)
	}
	return signals
}
