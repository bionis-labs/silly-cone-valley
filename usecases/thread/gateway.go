package thread

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type Agent interface {
	Recall(ctx context.Context, subject, query string) (string, error)
	Remember(ctx context.Context, title, text string) (string, error)
	Commit(ctx context.Context, commit, path string) (string, error)
	SuggestGoal(ctx context.Context, brief, project string) (string, error)
}

type Toolbox interface {
	OpenPersona(ctx context.Context, id domain.RunID, agent Agent) (run.GatewayAccess, error)
	Close(id domain.RunID)
}
