package desktop

import (
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func bindSummon(app *application.App, p *panel, logger *slog.Logger) {
	if err := app.GlobalShortcut.Register(summonShortcut, p.toggle); err != nil {
		logger.Warn("the summon shortcut is not registered, the tray icon still shows the window", "shortcut", summonShortcut, "error", err)
	}
}
