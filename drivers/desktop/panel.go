package desktop

import (
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	summonShortcut = "Alt+S"
	leaveFade      = 60 * time.Millisecond

	pageStateScript = "document.documentElement.setAttribute('data-panel','%s')"
	pageShown       = "shown"
	pageLeaving     = "leaving"
	pageAway        = "away"
)

type panel struct {
	app     *application.App
	window  *application.WebviewWindow
	logger  *slog.Logger
	placed  atomic.Bool
	leave   atomic.Int32
	leaving atomic.Bool
}

type summonAction int

const (
	summonShow summonAction = iota
	summonHide
)

func summonActionFor(visible, focused, leaving bool) summonAction {
	if visible && focused && !leaving {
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
	visible, focused, leaving := p.window.IsVisible(), p.window.IsFocused(), p.leaving.Load()
	p.logger.Debug("summon pressed", "visible", visible, "focused", focused, "leaving", leaving)
	if summonActionFor(visible, focused, leaving) == summonHide {
		p.hide()
		return
	}
	p.show()
}

func (p *panel) show() {
	p.leave.Add(1)
	p.leaving.Store(false)
	p.place()
	if p.window.IsMinimised() {
		p.window.UnMinimise()
	}
	p.window.Show()
	p.window.Focus()
	p.setPageState(pageShown)
}

func (p *panel) hide() {
	ticket := p.leave.Add(1)
	p.placed.Store(true)
	p.leaving.Store(true)
	p.setPageState(pageLeaving)
	time.AfterFunc(leaveFade, func() {
		if p.leave.Load() != ticket {
			return
		}
		p.window.Hide()
		p.setPageState(pageAway)
		p.leaving.Store(false)
		showArrowCursor()
	})
}

func (p *panel) setPageState(state string) {
	p.window.ExecJS(fmt.Sprintf(pageStateScript, state))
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
