package goal

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type PlanAck struct {
	Tasks int
}

type Agent interface {
	Propose(ctx context.Context, run domain.RunID, in domain.PlanInput) (PlanAck, error)
	Reply(ctx context.Context, run domain.RunID, answer string) error
}

type Toolbox interface {
	OpenHost(ctx context.Context, id domain.RunID, agent Agent) (run.GatewayAccess, error)
	Close(id domain.RunID)
}
