package land

import (
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type PullRequests interface {
	PullRequestPhase(ctx context.Context, address string) (string, error)
	MarkPullRequestReady(ctx context.Context, address string) error
	MergePullRequest(ctx context.Context, address string) error
}

type DeliveryTargets interface {
	DeliveryTarget(ctx context.Context) domain.DeliveryStage
}

type Ladder struct {
	Lander task.Lander
	Pulls  PullRequests
}

type Step struct {
	Current     domain.Landing
	Branch      domain.Branch
	PullRequest string
	Tip         func(ctx context.Context) (domain.GitHash, error)
	Request     task.LandRequest
}

func (l Ladder) Reach(ctx context.Context, step Step, target domain.DeliveryStage) (domain.Landing, string, error) {
	landing := step.Current
	stage := landing.Stage(l.phaseOf(ctx, landing))
	if target == domain.StageLocal {
		if landing == (domain.Landing{}) {
			landing = domain.LocalLanding(step.Branch)
		}
		return landing, "", nil
	}
	if l.Lander == nil {
		return domain.Landing{}, "", fmt.Errorf("%w: this engine cannot push", domain.ErrConflict)
	}
	wanted := target.CappedAt(domain.StageOpenPR)
	note := ""
	switch {
	case stage.Reaches(wanted):
	case landing.PullRequest() != "" && stage == domain.StageDraftPR:
		if err := l.Pulls.MarkPullRequestReady(ctx, landing.PullRequest()); err != nil {
			return domain.Landing{}, "", err
		}
	default:
		tip, err := step.Tip(ctx)
		if err != nil {
			return domain.Landing{}, "", err
		}
		req := step.Request
		req.Commit, req.Stage, req.PullRequest = tip, wanted, step.PullRequest
		if stage.HasPullRequest() {
			req.PullRequest = landing.PullRequest()
		}
		landed, err := l.Lander.Land(ctx, req)
		if err != nil {
			return domain.Landing{}, "", err
		}
		landing, note = landed.Landing, landed.Note
	}
	if target == domain.StageMerged {
		if landing.PullRequest() == "" {
			return domain.Landing{}, "", fmt.Errorf("%w: there is no pull request to merge", domain.ErrConflict)
		}
		if err := l.Pulls.MergePullRequest(ctx, landing.PullRequest()); err != nil {
			return domain.Landing{}, "", err
		}
	}
	return landing, note, nil
}

func (l Ladder) phaseOf(ctx context.Context, landing domain.Landing) domain.PullPhase {
	if landing.PullRequest() == "" || l.Pulls == nil {
		return domain.PullPhaseDraft
	}
	phase, err := l.Pulls.PullRequestPhase(ctx, landing.PullRequest())
	if err != nil {
		return domain.PullPhaseDraft
	}
	return domain.PullPhase(phase)
}

var errNoTip = errors.New("land: there is no commit to push")

func KnownTip(commit domain.GitHash) func(context.Context) (domain.GitHash, error) {
	return func(context.Context) (domain.GitHash, error) {
		if commit == (domain.GitHash{}) {
			return domain.GitHash{}, errNoTip
		}
		return commit, nil
	}
}
