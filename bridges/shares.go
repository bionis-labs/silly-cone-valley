package bridges

import (
	"context"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/sharefs"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/shares"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
)

type shareDisk struct {
	*sharefs.Store
	sharefs.Folders
}

type sharePlaces struct {
	askPlaces
	runs run.TaskRuns
}

func (p sharePlaces) FoldersOf(ctx context.Context, id domain.RunID) ([]string, error) {
	r, err := p.store.GetRun(ctx, id)
	if err != nil {
		return nil, err
	}
	folders := []string{r.Workspace().String()}
	found, ok, err := p.runs.Context(ctx, id)
	if err != nil || !ok {
		return folders, nil
	}
	for _, root := range found.Roots {
		if !slices.Contains(folders, root.Folder) {
			folders = append(folders, root.Folder)
		}
	}
	return folders, nil
}

type shareCards struct{ repo shares.Repository }

func (c shareCards) Cards(ctx context.Context, persona domain.PersonaID) ([]thread.ShareCard, error) {
	listing, err := c.repo.Shares(ctx, shares.Filter{Persona: persona})
	if err != nil {
		return nil, err
	}
	cards := make([]thread.ShareCard, 0, len(listing.Shares))
	for _, item := range listing.Shares {
		cards = append(cards, thread.ShareCard{Seq: item.Seq, Share: item.Share})
	}
	return cards, nil
}
