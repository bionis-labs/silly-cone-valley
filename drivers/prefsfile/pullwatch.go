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

type PullWatch struct{ file, fixes file }

var _ pullwatch.Store = (*PullWatch)(nil)

func NewPullWatch(path, fixesPath string, now func() time.Time, log *slog.Logger) *PullWatch {
	return &PullWatch{file: fileAt(path, "github watch", now, log), fixes: fileAt(fixesPath, "github fixes", now, log)}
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

type pullFixDTO struct {
	Told  string `json:"told,omitempty"`
	Tries int    `json:"tries,omitempty"`
	Spent bool   `json:"spent,omitempty"`
}

type pullFixesDTO struct {
	Version int                   `json:"version"`
	Pulls   map[string]pullFixDTO `json:"pulls"`
}

func (p *PullWatch) LoadFixes(ctx context.Context) (domain.PullFixes, error) {
	data, found, err := p.fixes.read(ctx)
	if !found || err != nil {
		return domain.PullFixes{}, err
	}
	var dto pullFixesDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return domain.PullFixes{}, p.fixes.unusable(ctx, "it is not a github fixes file of this version")
	}
	fixes := domain.PullFixes{}
	for address, fix := range dto.Pulls {
		fixes[address] = domain.PullFix(fix)
	}
	return fixes, nil
}

func (p *PullWatch) SaveFixes(ctx context.Context, fixes domain.PullFixes) error {
	dto := pullFixesDTO{Version: version, Pulls: map[string]pullFixDTO{}}
	for address, fix := range fixes {
		dto.Pulls[address] = pullFixDTO(fix)
	}
	data, err := json.Marshal(dto)
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return p.fixes.write(ctx, data)
}
