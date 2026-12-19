package prefsfile

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/pullwatch"
)

type pullWatchDTO struct {
	Version     int    `json:"version"`
	Watch       bool   `json:"watch"`
	HostActs    bool   `json:"host_acts"`
	PersonasAct bool   `json:"personas_act"`
	Delivery    string `json:"delivery,omitempty"`
}

type PullWatch struct{ file file }

var _ pullwatch.Store = (*PullWatch)(nil)

func NewPullWatch(path string, now func() time.Time, log *slog.Logger) *PullWatch {
	return &PullWatch{file: fileAt(path, "github watch", now, log)}
}

func (p *PullWatch) Load(ctx context.Context) (pullwatch.Settings, bool, error) {
	data, found, err := p.file.read(ctx)
	if !found || err != nil {
		return pullwatch.Settings{}, false, err
	}
	var dto pullWatchDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return pullwatch.Settings{}, false, p.file.unusable(ctx, "it is not a github watch file of this version")
	}
	return pullwatch.Settings{Watch: dto.Watch, HostActs: dto.HostActs, PersonasAct: dto.PersonasAct, Delivery: domain.DeliveryStage(dto.Delivery)}, true, nil
}

func (p *PullWatch) Save(ctx context.Context, settings pullwatch.Settings) error {
	data, err := json.Marshal(pullWatchDTO{Version: version, Watch: settings.Watch, HostActs: settings.HostActs, PersonasAct: settings.PersonasAct, Delivery: string(settings.Delivery)})
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return p.file.write(ctx, data)
}
