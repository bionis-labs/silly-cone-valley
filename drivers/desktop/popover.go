package desktop

import (
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	popoverName   = "office"
	popoverWidth  = 412
	popoverHeight = 240
	minSide       = 200
	maxWidth      = 720
	maxHeight     = 640
	popoverGap    = 6
	popoverPage   = "/mini.html"
	hideMessage   = "scv:hide"
	openMessage   = "scv:open "
	sizeMessage   = "scv:size "
	reclickWindow = 300 * time.Millisecond
)

type trayClick int

const (
	trayOpen trayClick = iota
	trayClose
	traySkip
)

func trayClickFor(visible bool, sinceFocusLost time.Duration) trayClick {
	switch {
	case visible:
		return trayClose
	case sinceFocusLost < reclickWindow:
		return traySkip
	default:
		return trayOpen
	}
}

func miniURL(marked string) string {
	parsed, err := url.Parse(marked)
	if err != nil {
		return marked
	}
	parsed.Path = popoverPage
	return parsed.String()
}

type miniAction struct {
	hide          bool
	href          string
	resize        bool
	width, height int
}

func parseSize(text string) (int, int, bool) {
	var width, height int
	var rest string
	if count, err := fmt.Sscanf(text, "%d %d%s", &width, &height, &rest); count != 2 || err == nil {
		return 0, 0, false
	}
	return min(max(width, minSide), maxWidth), min(max(height, minSide), maxHeight), true
}

func parseMiniMessage(message string) (miniAction, bool) {
	if message == hideMessage {
		return miniAction{hide: true}, true
	}
	if text, found := strings.CutPrefix(message, sizeMessage); found {
		width, height, ok := parseSize(text)
		return miniAction{resize: ok, width: width, height: height}, ok
	}
	href, found := strings.CutPrefix(message, openMessage)
	if !found || !routeHref.MatchString(href) || len(href) > maxHrefLength {
		return miniAction{}, false
	}
	return miniAction{href: href}, true
}

func fromEngine(current, origin string) bool {
	return origin != "" && strings.HasPrefix(current, origin+"/")
}

type popover struct {
	window *application.WebviewWindow
	tray   *application.SystemTray
	now    func() time.Time
	lostAt atomic.Int64
}

func newPopoverWindow(app *application.App, address string) *application.WebviewWindow {
	return app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             popoverName,
		Title:            "Silly-Cone Valley, the office",
		Width:            popoverWidth,
		Height:           popoverHeight,
		Frameless:        true,
		DisableResize:    true,
		AlwaysOnTop:      true,
		Hidden:           true,
		BackgroundColour: application.NewRGB(7, 11, 20),
		URL:              miniURL(address),
		Mac: application.MacWindow{
			WindowClass:        application.MacWindowClassPanel,
			PanelPreferences:   application.MacPanelPreferences{NonActivating: true},
			CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace | application.MacWindowCollectionBehaviorFullScreenAuxiliary,
		},
	})
}

func (p *popover) clicked() {
	since := p.now().Sub(time.Unix(0, p.lostAt.Load()))
	switch trayClickFor(p.window.IsVisible(), since) {
	case trayClose:
		p.window.Hide()
	case trayOpen:
		_ = p.tray.PositionWindow(p.window, popoverGap)
		p.window.Show().Focus()
	}
}

func (p *popover) hide() { p.window.Hide() }

func (p *popover) resize(width, height int) {
	p.window.SetSize(width, height)
	if p.window.IsVisible() {
		_ = p.tray.PositionWindow(p.window, popoverGap)
	}
}

func (p *popover) watch() {
	p.window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
		p.lostAt.Store(p.now().UnixNano())
		p.window.Hide()
	})
}
