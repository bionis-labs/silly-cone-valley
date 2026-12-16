package prefsfile

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/settings"
)

type settingsDTO struct {
	Version int               `json:"version"`
	Values  map[string]string `json:"values"`
}

type Settings struct{ file file }

var _ settings.Store = (*Settings)(nil)

func NewSettings(path string, now func() time.Time, log *slog.Logger) *Settings {
	return &Settings{file: fileAt(path, "engine settings", now, log)}
}

func (s *Settings) Load(ctx context.Context) (domain.LiveOverrides, bool, error) {
	data, found, err := s.file.read(ctx)
	if !found || err != nil {
		return domain.LiveOverrides{}, false, err
	}
	var dto settingsDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return domain.LiveOverrides{}, false, s.file.unusable(ctx, "it is not an engine settings file of this version")
	}
	overrides, err := domain.NewLiveOverrides(dto.Values)
	if err != nil {
		return domain.LiveOverrides{}, false, s.file.unusable(ctx, err.Error())
	}
	return overrides, true, nil
}

func (s *Settings) Save(ctx context.Context, overrides domain.LiveOverrides) error {
	data, err := json.Marshal(settingsDTO{Version: version, Values: overrides.Values()}, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return s.file.write(ctx, data)
}
