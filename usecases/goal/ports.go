package goal

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type Asks interface {
	Holds(ctx context.Context) (domain.AskHolds, error)
	WaitedIn(ctx context.Context, run domain.RunID) (bool, error)
}

type Environment interface {
	task.Environment
	After(d time.Duration) <-chan time.Time
}

type Store interface {
	task.Repository
	Snapshot(ctx context.Context) (roster.Snapshot, error)
}

type RepoSummary struct {
	Tree   []string
	Readme string
}

type Repositories interface {
	BaseCommit(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.GitHash, error)
	Remote(ctx context.Context, repository domain.Repository) (string, error)
	Summary(ctx context.Context, project domain.Project, commit domain.GitHash) (RepoSummary, error)
}

type StartRun struct {
	RunID      domain.RunID
	Persona    domain.PersonaID
	Prompt     string
	Agent      Agent
	Repository domain.Repository
	Base       domain.GitHash
	InPlace    bool
}

type Runs interface {
	CanStart(ctx context.Context, persona domain.PersonaID) error
	Start(ctx context.Context, req StartRun) error
	Reopen(ctx context.Context, id domain.RunID, agent Agent, inPlace bool) (run.TaskRun, error)
	Stop(ctx context.Context, id domain.RunID) error
	Close(id domain.RunID)
	IsHost(ctx context.Context, id domain.RunID) (bool, error)
}

type Tasks interface {
	Stop(ctx context.Context, taskID string) (task.TaskView, error)
	Cancel(ctx context.Context, taskID string) (task.TaskView, error)
}

type Kicker interface {
	Kick()
}

type Waiter interface {
	Reasons(ctx context.Context) map[domain.TaskID]schedule.Reason
}

type Loads interface {
	Load(ctx context.Context) []domain.RoleLoad
}

type PastDecision struct {
	ID    string
	Title string
	At    time.Time
}

type Decisions interface {
	PastDecisions(ctx context.Context, project domain.ProjectID, limit int) ([]PastDecision, error)
}

type Changes interface {
	GoalChanges(ctx context.Context, g domain.Goal) ([]domain.FileChange, error)
}

type PullRequests interface {
	PullRequestPhase(ctx context.Context, address string) (string, error)
	PullRequestHead(ctx context.Context, address string) (domain.PullHead, error)
	FetchCommit(ctx context.Context, repository domain.Repository, branch domain.Branch, commit domain.GitHash) error
	PullRequestChecks(ctx context.Context, address string) ([]domain.PullCheck, error)
}

type Issues interface {
	OpenIssues(ctx context.Context, repo string) ([]domain.Issue, error)
}

type Ships interface {
	HoldShip(id domain.GoalID) (release func(), ok bool)
	ShipFailure(id domain.GoalID) string
}
