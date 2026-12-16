package bridges

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/boardfile"
	"github.com/bionis-labs/silly-cone-valley/usecases/alwaysblue"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
)

type alwaysBluePeople struct {
	roster *roster.Service
}

func (p alwaysBluePeople) Known(ctx context.Context, id domain.PersonaID) (bool, error) {
	view, err := p.roster.List(ctx)
	if err != nil {
		return false, fmt.Errorf("bridges: read the roster: %w", err)
	}
	named := func(persona roster.PersonaView) bool { return persona.ID == id.String() }
	if slices.ContainsFunc(view.Personas, named) {
		return true, nil
	}
	return slices.ContainsFunc(view.Hirable, func(person roster.HirableView) bool { return person.Dismissed && named(person.PersonaView) }), nil
}

func newAlwaysBlue(cfg config.Config, people *roster.Service, now func() time.Time, logger *slog.Logger) *alwaysblue.Service {
	store := boardfile.New(cfg.AlwaysBluePath(), now, logger)
	return alwaysblue.New(store, alwaysBluePeople{roster: people}, now).WithLogger(logger)
}
