package bridges

import (
	"context"
	"log/slog"

	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
)

type appDesk struct {
	hostDesk
	bridges *Bridges
	logger  *slog.Logger
}

func (d appDesk) pages() httpapi.HostDesk {
	return httpapi.NewHostDesk(d.bridges.HTTPOptions(nil, "", d.logger))
}

func (d appDesk) AppPages() []string { return httpapi.HostPages() }

func (d appDesk) AppCommands() []string { return httpapi.HostCommands() }

func (d appDesk) ReadApp(ctx context.Context, page, id string) ([]byte, error) {
	return d.pages().Read(ctx, page, id)
}

func (d appDesk) ChangeApp(ctx context.Context, command string, payload []byte) ([]byte, error) {
	return d.pages().Change(ctx, command, payload)
}
