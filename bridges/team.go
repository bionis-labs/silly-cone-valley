package bridges

import (
	"context"
	"log/slog"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/mcpgateway"
	"github.com/bionis-labs/silly-cone-valley/usecases/handoff"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/suggestion"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type teamCounts struct {
	store interface {
		Snapshot(ctx context.Context) (roster.Snapshot, error)
	}
}

func (t teamCounts) Counts(ctx context.Context) (map[domain.Role]int, error) {
	team, err := t.store.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[domain.Role]int{}
	for _, p := range team.Personas {
		if !p.Dismissed() {
			counts[p.Role()]++
		}
	}
	return counts, nil
}

type teamBoard struct {
	store interface {
		Snapshot(ctx context.Context) (roster.Snapshot, error)
		Board(ctx context.Context) (task.Snapshot, error)
		Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
	}
	runs interface {
		LiveOf(ctx context.Context, persona domain.PersonaID) (run.LiveRun, bool, error)
	}
}

func (t teamBoard) ForHost(ctx context.Context, persona domain.PersonaID, marker string) (string, error) {
	p, err := t.store.Get(ctx, persona)
	if err != nil || p.Role() != domain.RoleHost {
		return "", err
	}
	return t.Section(ctx, marker)
}

func (t teamBoard) Section(ctx context.Context, marker string) (string, error) {
	team, err := t.store.Snapshot(ctx)
	if err != nil {
		return "", err
	}
	board, err := t.store.Board(ctx)
	if err != nil {
		return "", err
	}
	projects := map[domain.ProjectID]string{}
	for _, p := range board.Projects {
		projects[p.ID()] = p.Name().String()
	}
	var rows []domain.BoardRow
	for _, p := range team.Personas {
		if p.Dismissed() || p.Role() == domain.RoleHost {
			continue
		}
		row := domain.BoardRow{Name: p.Name().String(), Role: p.Role(), Busy: p.ChangeWaits()}
		if t.runs != nil {
			live, held, err := t.runs.LiveOf(ctx, p.ID())
			if err != nil {
				return "", err
			}
			row.Busy = row.Busy || held && !isIdleChat(live)
		}
		for _, work := range board.Tasks {
			if work.Persona() != p.ID() {
				continue
			}
			switch work.State() {
			case domain.TaskStateActive:
				row.Doing, row.Project = work.Contract().Title().String(), projects[work.ProjectID()]
			case domain.TaskStateReady:
				row.Waiting++
			}
		}
		rows = append(rows, row)
	}
	return domain.TeamBoardSection(marker, rows), nil
}

type workRequests struct {
	b       *Bridges
	store   Store
	suggest *suggestion.Service
}

func (w *workRequests) Request(ctx context.Context, run domain.RunID, what, why, role string) (string, error) {
	places := askPlaces{store: w.store, reviews: w.b.Review, rooms: w.b.Room, goals: w.b.Goal}
	origin, err := places.OriginOf(ctx, run)
	if err != nil {
		return "", err
	}
	standing, err := places.Standing(ctx, origin)
	if err != nil {
		return "", err
	}
	if _, err := w.suggest.Request(ctx, suggestion.Request{From: origin.Persona, Project: standing.Project, What: what, Why: why, Role: role}); err != nil {
		return "", err
	}
	return "Asked the host for this. The owner decides; you get a message when they have.", nil
}

func (b *Bridges) wireTeam(toolbox *mcpgateway.Toolbox, store Store) {
	b.Run.WithTeam(teamCounts{store})
	toolbox.WithRequests(b.requests)
}

func (b *Bridges) newHandoff(store Store, logger *slog.Logger) *handoff.Service {
	return handoff.New(store, b.Goal, func(ctx context.Context, persona domain.PersonaID, text string) error {
		_, err := b.Thread.Send(ctx, persona.String(), text)
		return err
	}).WithLogger(logger)
}

func (b *Bridges) newSuggestions(store Store, logger *slog.Logger) *suggestion.Service {
	service := suggestion.New(store, b.Goal, b.Environment).AfterResolve(b.Schedule.Kick).WithLogger(logger).WithTell(func(ctx context.Context, persona domain.PersonaID, text string) error {
		_, err := b.Thread.Send(ctx, persona.String(), text)
		return err
	})
	b.requests = &workRequests{b: b, store: store, suggest: service}
	return service
}
