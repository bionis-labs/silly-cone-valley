package review

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type Sibling struct {
	Task    string
	Title   string
	State   string
	Changed []string
}

type Overlap struct {
	Path  string
	Tasks []string
}

type SpotSource struct {
	Source string
	Ref    string
	Tool   string
}

type SpotClaim struct {
	Claim   string
	Line    int
	Sources []SpotSource
}

type Brief struct {
	Task        string
	Title       string
	Objective   string
	Criteria    []task.CriterionView
	Constraints []string
	Scope       []string
	Checklist   []task.ChecklistView
	Attempt     int
	Commit      string
	Categories  []string
	Changed     []task.FileStat
	Goal        string
	Siblings    []Sibling
	Overlaps    []Overlap
	SpotCheck   []SpotClaim
	Roots       []BriefRoot
}

type BriefRoot struct {
	Root   string
	Folder string
	Commit string
}

type DiffQuery struct {
	Task   string
	Path   string
	Offset int
	Limit  int
}

type DiffPage struct {
	Task      string
	Path      string
	Text      string
	Offset    int
	Lines     int
	Total     int
	More      bool
	Truncated bool
}

type VerdictAck struct {
	Verdict  string
	Findings int
	Dropped  int
}

type Agent interface {
	Brief(ctx context.Context, run domain.RunID) (Brief, error)
	Diff(ctx context.Context, run domain.RunID, q DiffQuery) (DiffPage, error)
	Verdict(ctx context.Context, run domain.RunID, in domain.VerdictInput) (VerdictAck, error)
}

type ResearchAgent interface {
	Agent
	HasInputs(ctx context.Context, run domain.RunID) (bool, error)
	ReadRecord(ctx context.Context, run domain.RunID, id string, offset int) (string, error)
	FetchPage(ctx context.Context, run domain.RunID, url string, offset int) (string, error)
}

type Toolbox interface {
	OpenReview(ctx context.Context, id domain.RunID, agent Agent) (run.GatewayAccess, error)
	OpenResearchReview(ctx context.Context, id domain.RunID, agent ResearchAgent) (run.GatewayAccess, error)
	Close(id domain.RunID)
}
