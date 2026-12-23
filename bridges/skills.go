package bridges

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/bionis-labs/silly-cone-valley/config"
	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/httpapi"
	"github.com/bionis-labs/silly-cone-valley/drivers/skillfs"
	"github.com/bionis-labs/silly-cone-valley/drivers/webfetch"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

func (b *Bridges) keepSkillsUpdated() {
	_, err := domain.ParseAppVersion(httpapi.Version)
	released := err == nil
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Skills.KeepUpdated(ctx, b.Environment, func() bool { return released && b.Settings.Live().SkillUpdates })
	}()
	b.closers = append(b.closers, func() error {
		cancel()
		<-done
		return nil
	})
}

type skillPeople struct {
	roster *roster.Service
}

func personOf(view roster.PersonaView) (skills.Person, error) {
	id, err := domain.ParsePersonaID(view.ID)
	if err != nil {
		return skills.Person{}, err
	}
	role, err := domain.ParseRole(view.Role)
	if err != nil {
		return skills.Person{}, err
	}
	return skills.Person{ID: id, Name: view.Name, Role: role}, nil
}

func (p skillPeople) Floor(ctx context.Context) ([]skills.Person, error) {
	view, err := p.roster.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("bridges: read the roster: %w", err)
	}
	people := make([]skills.Person, 0, len(view.Personas))
	for _, persona := range view.Personas {
		person, err := personOf(persona)
		if err != nil {
			return nil, err
		}
		people = append(people, person)
	}
	return people, nil
}

func (p skillPeople) Known(ctx context.Context, id domain.PersonaID) (skills.Person, error) {
	view, err := p.roster.Get(ctx, id.String())
	if err != nil {
		return skills.Person{}, err
	}
	return personOf(view)
}

func newSkills(cfg config.Config, people *roster.Service, now func() time.Time, logger *slog.Logger, fetcher *webfetch.Fetcher) *skills.Service {
	library := skillfs.New(cfg.SkillsDir(), skillfs.Shipped(), now, logger)
	choices := skillfs.NewChoices(cfg.SkillsDir(), now, logger)
	catalogue, err := skillfs.Catalogue()
	if err != nil {
		logger.Error("skills: the embedded catalogue is unusable and is left out", "error", err)
	}
	return skills.New(library, choices, skillPeople{roster: people}, now).WithFetcher(fetcher).WithDownloader(fetcher).WithGlobal(skillfs.NewGlobal(cfg.Home)).WithCatalogue(catalogue).WithOwnerSkills(skillfs.NewOwner(cfg.OwnerSkillsDir())).WithRunFolders(cfg.SkillRunsDir()).WithLogger(logger)
}
