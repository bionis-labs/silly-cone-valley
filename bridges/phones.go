package bridges

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/drivers/sshfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/phones"
)

const envBinary = "/usr/bin/env"

type phoneHost struct {
	root       string
	customRoot bool
	host       atomic.Pointer[phones.Host]
}

func newPhoneHost(cfg config.Config) *phoneHost {
	return &phoneHost{root: cfg.Root, customRoot: cfg.Set["SCV_ROOT"]}
}

func newPhones(cfg config.Config) (*phones.Service, *phoneHost) {
	host := newPhoneHost(cfg)
	return phones.New(sshfile.New(cfg.Home), host), host
}

func phoneKeysPath(home string) string { return sshfile.Path(home) }

func (h *phoneHost) Host() phones.Host {
	if host := h.host.Load(); host != nil {
		return *host
	}
	return phones.Host{}
}

func (h *phoneHost) listen(port int, scvd string) error {
	command, err := phoneCommand(scvd, h.root, h.customRoot)
	if err != nil {
		return err
	}
	h.host.Store(&phones.Host{Port: port, Command: command})
	return nil
}

func phoneCommand(scvd, root string, customRoot bool) (string, error) {
	if !filepath.IsAbs(scvd) {
		return "", fmt.Errorf("the engine's path %q is not absolute", scvd)
	}
	parts := []string{envBinary}
	if customRoot {
		quotedRoot, err := shellQuoted("the engine's data folder", root)
		if err != nil {
			return "", err
		}
		parts = append(parts, "SCV_ROOT="+quotedRoot)
	}
	quotedScvd, err := shellQuoted("the engine's path", scvd)
	if err != nil {
		return "", err
	}
	return strings.Join(append(parts, quotedScvd, "open"), " "), nil
}

func shellQuoted(what, value string) (string, error) {
	if strings.Contains(value, "'") {
		return "", fmt.Errorf("%s has a single quote in it, which a phone's key line cannot carry", what)
	}
	return "'" + value + "'", nil
}

func (b *Bridges) Listening(port int, scvd string) error {
	return b.phoneHost.listen(port, scvd)
}
