package integrate

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/land"
)

var (
	ErrUnrelatedHistory = errors.New("integrate: the task branch has no history in common with the goal branch")
	ErrBranchMoved      = errors.New("integrate: the task branch is not at the commit that was verified")
	ErrForkMoved        = errors.New("integrate: the task branch meets the goal branch somewhere other than the base its review compared against")
	ErrBranchCheckedOut = errors.New("integrate: the goal branch is checked out in a folder the app did not make")
)

type MergeRequest struct {
	Root     string
	Branch   domain.Branch
	Onto     domain.Subject
	Verified domain.GitHash
	Base     domain.GitHash
	Message  string
	Attrs    domain.GitHash
}

type MergeResult struct {
	Merged    domain.Subject
	Contained bool
	Conflicts []string
	Report    string
	ForkPoint domain.GitHash
}

func (r MergeResult) Conflicted() bool { return len(r.Conflicts) > 0 }

type Git interface {
	OpenGoalBranch(ctx context.Context, branch domain.Branch, repository domain.Repository, rootBase domain.GitHash) (root string, err error)
	Remote(ctx context.Context, repository domain.Repository) (string, error)
	Tip(ctx context.Context, root string, branch domain.Branch) (domain.Subject, error)
	Merge(ctx context.Context, req MergeRequest) (MergeResult, error)
	CanAdvance(ctx context.Context, root string, branch domain.Branch, from, to domain.GitHash) error
	Advance(ctx context.Context, root string, branch domain.Branch, from, to domain.GitHash) error
	IsAncestor(ctx context.Context, root string, ancestor, descendant domain.GitHash) (bool, error)
	Contains(ctx context.Context, root string, branch domain.Branch, commit domain.GitHash) (bool, error)
	Changes(ctx context.Context, root string, base domain.GitHash, head domain.Subject) ([]domain.FileChange, error)
	MergedTasks(ctx context.Context, root string, from, to domain.GitHash, paths []string) ([]MergedTask, error)
	FirstParents(ctx context.Context, root string, from, to domain.GitHash) ([]ChainCommit, error)
}

type ChainCommit struct {
	Commit  domain.GitHash
	Parents []domain.GitHash
	Subject string
}

type MergedTask struct {
	ID    domain.TaskID
	Paths []string
}

type Rooms interface {
	MergeConflict(ctx context.Context, task, other domain.Task, root domain.RootID, tip domain.GitHash, conflicts []string, report string) error
}

type Publisher interface {
	Publish(ctx context.Context, t domain.Task) (domain.RecordID, error)
}

type Observer interface {
	Integrated(ctx context.Context, t domain.Task, g domain.Goal)
}

type PushPolicy interface {
	ShipPullRequestWork(ctx context.Context) bool
	DeliveryTarget(ctx context.Context) domain.DeliveryStage
}

type PullRequests = land.PullRequests
