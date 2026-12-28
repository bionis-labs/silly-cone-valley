package bridges

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	folderlisting "github.com/bionis-labs/silly-cone-valley/usecases/folders"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type hostDesk struct {
	hosts interface {
		IsHost(ctx context.Context, persona domain.PersonaID) bool
	}
	turns interface {
		OwnerAsked(persona domain.PersonaID) bool
	}
	store Store
}

func (b *Bridges) hostDesk(store Store) hostDesk {
	return hostDesk{hosts: b.Suggestion, turns: b.Thread, store: store}
}

func (d hostDesk) IsHost(ctx context.Context, persona domain.PersonaID) bool {
	return d.hosts.IsHost(ctx, persona)
}

func (d hostDesk) OwnerAsked(persona domain.PersonaID) bool { return d.turns.OwnerAsked(persona) }

func (d hostDesk) Projects(ctx context.Context) ([]domain.Project, error) {
	board, err := d.store.Board(ctx)
	if err != nil {
		return nil, err
	}
	return board.Projects, nil
}

type projectDesk struct {
	*task.Service
	hostDesk
	folders *folderlisting.Service
}

func (d projectDesk) List(ctx context.Context, q folderlisting.Query) (folderlisting.View, error) {
	return d.folders.List(ctx, q)
}
