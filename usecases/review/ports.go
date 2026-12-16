package review

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type Environment interface {
	task.Environment
	After(d time.Duration) <-chan time.Time
}

type Roster interface {
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type StartRun struct {
	RunID         domain.RunID
	Persona       domain.PersonaID
	Workspace     string
	Roots         []domain.RootPlace
	Prompt        string
	Detached      bool
	FreshReviewer bool
	Web           domain.WebAccess
	Agent         ResearchAgent
}

type Runs interface {
	CanStart(ctx context.Context, persona domain.PersonaID) error
	FreshSubagents(ctx context.Context, persona domain.PersonaID) bool
	Start(ctx context.Context, req StartRun) error
	Reopen(ctx context.Context, id domain.RunID, agent ResearchAgent, web domain.WebAccess, freshReviewer bool) (run.TaskRun, error)
	Stop(ctx context.Context, id domain.RunID) error
	Close(id domain.RunID)
	LeftReviewer(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error)
}

type Git interface {
	Head(ctx context.Context, root string, branch domain.Branch) (domain.Subject, error)
	Changes(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error)
	Diff(ctx context.Context, root string, base domain.GitHash, head domain.Subject) (task.Diff, error)
	Look(ctx context.Context, repository domain.Repository, name string, commit domain.GitHash) (dir string, err error)
	Unlook(ctx context.Context, repository domain.Repository, dir string) error
	LineCount(ctx context.Context, root string, commit domain.GitHash, path string) (int, error)
	FolderLines(ctx context.Context, folder, path string) (int, error)
	FolderDiff(ctx context.Context, folder, backup string, changes domain.FolderChanges) (task.Diff, error)
	Show(ctx context.Context, root string, commit domain.GitHash, path string) (string, bool, error)
}

type Research interface {
	Evidence(ctx context.Context, t domain.Task) (domain.ResearchEvidence, error)
	ReviewEvidence(ctx context.Context, t domain.Task, review domain.RunID) (domain.ResearchEvidence, error)
	ReviewFetch(ctx context.Context, task domain.TaskID, review domain.RunID, url string, offset int) (string, error)
	ReadInput(ctx context.Context, t domain.Task, record string, offset int) (string, error)
}

type Asks interface {
	Holds(ctx context.Context) (domain.AskHolds, error)
	WaitedIn(ctx context.Context, run domain.RunID) (bool, error)
}

type Tasks interface {
	Board(ctx context.Context) (task.Snapshot, error)
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	UpdateTask(ctx context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error)
}
