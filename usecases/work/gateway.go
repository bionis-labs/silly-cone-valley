package work

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

type Submission struct {
	Commit    domain.GitHash
	Roots     []domain.RootSubject
	Review    domain.ReviewLevel
	Raised    bool
	Consult   domain.Role
	Consulted bool
}

type InputReader interface {
	HasInputs(ctx context.Context, run domain.RunID) (bool, error)
	ReadRecord(ctx context.Context, run domain.RunID, id string, offset int) (string, error)
}

type Agent interface {
	InputReader
	Submit(ctx context.Context, run domain.RunID, checklist []domain.ChecklistEntry, review domain.ReviewChoiceInput, consult domain.ConsultInput) (Submission, error)
	Block(ctx context.Context, run domain.RunID, reason, conflictsWith string) (note string, err error)
	Note(ctx context.Context, run domain.RunID, text string) error
}

type ResearchAgent interface {
	InputReader
	SubmitReport(ctx context.Context, run domain.RunID, report domain.ResearchInput, review domain.ReviewChoiceInput) (Submission, error)
	FetchPage(ctx context.Context, run domain.RunID, url string, offset int) (string, error)
	Block(ctx context.Context, run domain.RunID, reason, conflictsWith string) (note string, err error)
	Note(ctx context.Context, run domain.RunID, text string) error
}

type Toolbox interface {
	Open(ctx context.Context, id domain.RunID, agent Agent) (run.GatewayAccess, error)
	OpenResearch(ctx context.Context, id domain.RunID, agent ResearchAgent) (run.GatewayAccess, error)
	Close(id domain.RunID)
}
