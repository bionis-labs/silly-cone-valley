package desktop

import (
	"log/slog"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const summonShortcut = "Alt+S"

type panel struct {
	app    *application.App
	window *application.WebviewWindow
	logger *slog.Logger
	placed atomic.Bool
}

type summonAction int

const (
	summonShow summonAction = iota
	summonHide
)

func summonActionFor(visible, focused bool) summonAction {
	if visible && focused {
		return summonHide
	}
	return summonShow
}

func centeredBounds(workArea application.Rect, width, height int) application.Rect {
	width, height = min(width, workArea.Width), min(height, workArea.Height)
	return application.Rect{
		X:      workArea.X + (workArea.Width-width)/2,
		Y:      workArea.Y + (workArea.Height-height)/2,
		Width:  width,
		Height: height,
	}
}

func (p *panel) toggle() {
	visible, focused := p.window.IsVisible(), p.window.IsFocused()
	p.logger.Debug("summon pressed", "visible", visible, "focused", focused)
	if summonActionFor(visible, focused) == summonHide {
		p.hide()
		return
	}
	p.show()
}

func (p *panel) show() {
	p.place()
	if p.window.IsMinimised() {
		p.window.UnMinimise()
	}
	p.window.Show()
	p.window.Focus()
}

func (p *panel) hide() {
	p.placed.Store(true)
	p.window.Hide()
	showArrowCursor()
}

func (p *panel) place() {
	if p.window.IsVisible() || p.placed.Load() {
		return
	}
	screen := p.app.Screen.GetPrimary()
	if screen == nil {
		p.logger.Warn("no primary screen, keeping the window where it is")
		return
	}
	p.window.SetBounds(centeredBounds(screen.WorkArea, windowWidth, windowHeight))
	p.placed.Store(true)
}
