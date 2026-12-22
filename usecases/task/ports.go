package task

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

var (
	ErrNoFolder       = errors.New("no folder at that path")
	ErrNotRepository  = errors.New("not a git repository")
	ErrNoBranch       = errors.New("no such branch")
	ErrBareRepository = errors.New("a bare repository, with no working folder")
	ErrRepositoryTop  = errors.New("the folder is the top of a git repository")
)

type Snapshot struct {
	AsOf     uint64
	Projects []domain.Project
	Tasks    []domain.Task
	Goals    []domain.Goal

	StateSince map[domain.TaskID]time.Time
	GoalSince  map[domain.GoalID]time.Time
}

func (s Snapshot) ActiveTaskOfRun(id domain.RunID) (domain.Task, bool) {
	i := slices.IndexFunc(s.Tasks, func(t domain.Task) bool { return t.State() == domain.TaskStateActive && t.Run() == id })
	if i < 0 {
		return domain.Task{}, false
	}
	return s.Tasks[i], true
}

type ProjectWork struct {
	Tasks []domain.Task
	Goals []domain.Goal
}

type Repository interface {
	SaveProject(ctx context.Context, p domain.Project, events ...domain.Event) error
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
	UpdateProject(ctx context.Context, id domain.ProjectID, change func(domain.Project) (domain.Project, []domain.Event, error)) (domain.Project, error)
	UpdateProjectWithWork(ctx context.Context, id domain.ProjectID, change func(domain.Project, ProjectWork) (domain.Project, []domain.Event, error)) (domain.Project, error)
	SaveTask(ctx context.Context, t domain.Task, events ...domain.Event) error
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	UpdateTask(ctx context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error)
	SaveGoal(ctx context.Context, g domain.Goal, events ...domain.Event) error
	GetGoal(ctx context.Context, id domain.GoalID) (domain.Goal, error)
	UpdateGoal(ctx context.Context, id domain.GoalID, change func(domain.Goal) (domain.Goal, []domain.Event, error)) (domain.Goal, error)
	GoalHistory(ctx context.Context, id domain.GoalID, after uint64, limit int) ([]feed.Entry, error)
	Board(ctx context.Context) (Snapshot, error)
	TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error)
	SaveReceipt(ctx context.Context, r domain.Receipt, events ...domain.Event) error
	Receipts(ctx context.Context, id domain.TaskID) ([]domain.Receipt, error)
}

type Personas interface {
	Get(ctx context.Context, id domain.PersonaID) (domain.Persona, error)
}

type FileStat struct {
	Path    string
	Kind    domain.ChangeKind
	Added   int
	Removed int
	InPlace bool
}

type Diff struct {
	Files     []FileStat
	Text      string
	Truncated bool
}

type Repositories interface {
	ResolveFolder(ctx context.Context, folder domain.Repository) (domain.Repository, error)
	BaseCommit(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.GitHash, error)
	Head(ctx context.Context, root string, branch domain.Branch) (domain.Subject, error)
	Changes(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error)
	Diff(ctx context.Context, root string, base domain.GitHash, head domain.Subject) (Diff, error)
	FolderDiff(ctx context.Context, folder, backup string, changes domain.FolderChanges) (Diff, error)
	Blob(ctx context.Context, root string, commit domain.GitHash, path string, limit int) (body []byte, truncated bool, err error)
}

type LandRequest struct {
	Repository  domain.Repository
	Task        domain.TaskID
	Branch      domain.Branch
	PullRequest string
	Stage       domain.DeliveryStage
	Commit      domain.GitHash
	Base        domain.Branch
	Title       string
	Body        string
}

type LandResult struct {
	Landing domain.Landing
	Note    string
}

type Lander interface {
	Land(ctx context.Context, req LandRequest) (LandResult, error)
}

var ErrBaseMissing = errors.New("the base commit of the task is gone from the repository")

type Opener interface {
	Open(ctx context.Context, url string) error
}

var ErrNoRemote = errors.New("the repository has no origin remote to push to")

type RepositoryIdentity interface {
	Identity(ctx context.Context, repository domain.Repository) (string, error)
	Remote(ctx context.Context, repository domain.Repository) (string, error)
}
