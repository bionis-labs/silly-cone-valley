package bridges

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/prefsfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/notifyprefs"
)

func newNotifyPrefs(cfg config.Config, now func() time.Time, logger *slog.Logger) *notifyprefs.Service {
	return notifyprefs.New(prefsfile.New(cfg.NotificationsPath(), now, logger), notifyDefaults(cfg.Standup, logger))
}

func notifyDefaults(standup config.Standup, logger *slog.Logger) domain.NotifyPrefs {
	if !standup.Quiet {
		return domain.NotifyPrefs{}
	}
	quiet := fmt.Sprintf("%02d:%02d-%02d:%02d", standup.QuietFrom/60, standup.QuietFrom%60, standup.QuietTo/60, standup.QuietTo%60)
	prefs, err := domain.NewNotifyPrefs(nil, quiet)
	if err != nil {
		logger.Warn("bridges: the quiet hours of the standup are not usable for notifications", "error", err)
		return domain.NotifyPrefs{}
	}
	return prefs
}
