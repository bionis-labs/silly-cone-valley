package desktop

import (
	_ "embed"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed tray-template.png
var trayTemplateIcon []byte

//go:embed tray-colour.png
var trayColourIcon []byte

func addTray(app *application.App, p *panel) *application.SystemTray {
	menu := app.NewMenu()
	menu.Add("Show or hide").SetAccelerator(summonShortcut).OnClick(func(*application.Context) { p.toggle() })
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })

	tray := app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayTemplateIcon)
	} else {
		tray.SetIcon(trayColourIcon)
	}
	tray.SetTooltip("Silly-Cone Valley")
	tray.SetMenu(menu)
	tray.OnRightClick(tray.OpenMenu)
	return tray
}
