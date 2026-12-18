package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"log/slog"
	"net/url"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/bionis-labs/silly-cone-valley/bridges/mobilelink"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
	"github.com/bionis-labs/silly-cone-valley/usecases/connect"
)

const appHost = "wails.localhost"

var errNotReady = errors.New("The app is still starting.")

//go:embed all:frontend/dist
var assets embed.FS

type windowBinder interface {
	bind(*application.WebviewWindow)
}

type latePins struct {
	service atomic.Pointer[connect.Service]
}

func (p *latePins) PinnedKey(ctx context.Context, id domain.HostID) (string, bool) {
	service := p.service.Load()
	if service == nil {
		return "", false
	}
	return service.PinnedKey(ctx, id)
}

func (p *latePins) Pin(ctx context.Context, id domain.HostID, pin string) error {
	service := p.service.Load()
	if service == nil {
		return errNotReady
	}
	return service.Pin(ctx, id, pin)
}

func droppedURL(id domain.HostID) string {
	return "https://" + appHost + "/#dropped=" + url.QueryEscape(id.String())
}

func wire(p platform) *mobile.Service {
	hosts := mobile.NewHostFile(p.dir)
	pins := &latePins{}
	link := mobilelink.NewMobileLink(p.vault, pins, func(id domain.HostID) {
		if err := p.nav.Navigate(droppedURL(id), true); err != nil {
			slog.Warn("scv-mobile: the connection page could not be opened after a drop", "host", id, "error", err)
		}
	})
	service := connect.New(hosts, link, mobilelink.NewPairingVault(p.vault), mobilelink.NewPairer())
	pins.service.Store(service)
	return mobile.NewService(mobilelink.NewMobileConnector(service, hosts), p.nav, p.vault)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	p, err := newPlatform()
	if err != nil {
		return err
	}
	page, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name:     "SCV",
		Services: []application.Service{application.NewService(wire(p))},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(page)},
		Mac:      application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: "SCV", Width: 390, Height: 844, URL: "/"})
	if binder, ok := p.nav.(windowBinder); ok {
		binder.bind(window)
	}
	return app.Run()
}
