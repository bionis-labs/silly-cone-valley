package prefsfile

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/appearance"
)

type appearanceDTO struct {
	Version int    `json:"version"`
	Primary string `json:"primary"`
	Accent  string `json:"accent"`
	Theme   string `json:"theme"`
}

type Appearance struct{ file file }

var _ appearance.Store = (*Appearance)(nil)

func NewAppearance(path string, now func() time.Time, log *slog.Logger) *Appearance {
	return &Appearance{file: fileAt(path, "appearance", now, log)}
}

func (a *Appearance) Load(ctx context.Context) (domain.OwnerColours, bool, error) {
	data, found, err := a.file.read(ctx)
	if !found || err != nil {
		return domain.OwnerColours{}, false, err
	}
	var dto appearanceDTO
	if err := json.Unmarshal(data, &dto, json.RejectUnknownMembers(true)); err != nil || dto.Version != version {
		return domain.OwnerColours{}, false, a.file.unusable(ctx, "it is not an appearance file of this version")
	}
	colours, err := domain.ParseOwnerColours(dto.Primary, dto.Accent, dto.Theme)
	if err != nil {
		return domain.OwnerColours{}, false, a.file.unusable(ctx, err.Error())
	}
	return colours, true, nil
}

func (a *Appearance) Save(ctx context.Context, colours domain.OwnerColours) error {
	data, err := json.Marshal(appearanceDTO{Version: version, Primary: colours.Primary(), Accent: colours.Accent(), Theme: colours.Theme()})
	if err != nil {
		return fmt.Errorf("prefsfile: encode: %w", err)
	}
	return a.file.write(ctx, data)
}
