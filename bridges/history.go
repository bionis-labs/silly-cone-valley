package bridges

import (
	"context"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/history"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

func (w *wiring) history() error {
	b := w.b
	past := history.New(b.Records, w.store)
	b.Goal.WithDecisions(pastDecisions{past})
	b.Toolbox.WithHistory(historyDesk{Service: past, hosts: b.Suggestion, runs: b.Run, projects: w.store})
	return nil
}

type historyDesk struct {
	*history.Service
	hosts interface {
		IsHost(ctx context.Context, persona domain.PersonaID) bool
	}
	runs interface {
		Detail(ctx context.Context, id string, after uint64, limit int) (run.RunDetail, error)
	}
	projects projectBoard
}

func (d historyDesk) IsHost(ctx context.Context, persona domain.PersonaID) bool {
	return d.hosts.IsHost(ctx, persona)
}

func (d historyDesk) PersonaOf(ctx context.Context, id domain.RunID) (domain.PersonaID, error) {
	detail, err := d.runs.Detail(ctx, id.String(), 0, 1)
	if err != nil {
		return "", err
	}
	return domain.ParsePersonaID(detail.Run.PersonaID)
}

func (d historyDesk) ProjectNamed(ctx context.Context, name string) (domain.ProjectID, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil
	}
	board, err := d.projects.Board(ctx)
	if err != nil {
		return "", err
	}
	return domain.PickProject(board.Projects, name)
}

func (d historyDesk) ProjectNames(ctx context.Context) (map[domain.ProjectID]string, error) {
	board, err := d.projects.Board(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[domain.ProjectID]string, len(board.Projects))
	for _, p := range board.Projects {
		names[p.ID()] = p.Name().String()
	}
	return names, nil
}
