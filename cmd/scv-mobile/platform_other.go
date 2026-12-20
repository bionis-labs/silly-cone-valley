//go:build !android

package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/bionis-labs/silly-cone-valley/drivers/mobile"
)

var errNoWindow = errors.New("The app has no window to open the page in.")

type windowNavigator struct {
	window atomic.Pointer[application.WebviewWindow]
}

func (n *windowNavigator) bind(window *application.WebviewWindow) { n.window.Store(window) }

func (n *windowNavigator) Remotes([]mobile.RemoteChoice, string) error { return nil }

func (n *windowNavigator) Reconnecting(string) error { return nil }

func (n *windowNavigator) Reconnected() error { return nil }

func (n *windowNavigator) Navigate(target string, _ bool) error {
	window := n.window.Load()
	if window == nil {
		return errNoWindow
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return err
	}
	if parsed.Host == appHost {
		parsed.Scheme, parsed.Host = "", ""
	}
	window.SetURL(parsed.String())
	return nil
}

func newPlatform() (platform, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return platform{}, err
	}
	return platform{dir: filepath.Join(base, "scv-mobile"), vault: mobile.NewFakeVault(), nav: &windowNavigator{}}, nil
}
