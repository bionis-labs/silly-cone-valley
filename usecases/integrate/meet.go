package integrate

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Meeting struct {
	Pin       domain.Pin
	Delivered []domain.RootSubject
	Report    string
}

func (s *Service) Meet(ctx context.Context, t domain.Task, delivered []domain.RootSubject) (Meeting, error) {
	goal, err := s.repo.GetGoal(ctx, t.GoalID())
	if err != nil {
		return Meeting{}, err
	}
	project, err := s.repo.GetProject(ctx, t.ProjectID())
	if err != nil {
		return Meeting{}, err
	}
	attempts, err := s.attempts(ctx, t, goal, project, delivered)
	if err != nil {
		return Meeting{}, err
	}
	met := Meeting{Pin: t.Pin(), Delivered: slices.Clone(delivered)}
	for _, a := range attempts {
		result, report, err := s.mergeOnto(ctx, a, a.prev.Commit())
		if errors.Is(err, ErrBranchMoved) {
			return Meeting{}, fmt.Errorf("%w: the task branch%s moved while it was handed in, submit again", domain.ErrConflict, a.ofRoot())
		}
		if err != nil {
			return Meeting{}, err
		}
		if report != "" {
			return Meeting{Report: report}, nil
		}
		if result.Contained {
			i := slices.IndexFunc(met.Delivered, func(d domain.RootSubject) bool { return d.Root == a.root })
			met.Delivered[i].Subject = domain.Subject{}
			continue
		}
		met.Pin = met.Pin.WithBase(a.root, a.prev.Commit())
	}
	return met, nil
}

func (s *Service) mergeOnto(ctx context.Context, a attempt, base domain.GitHash) (MergeResult, string, error) {
	result, err := s.git.Merge(ctx, MergeRequest{
		Root: a.dir, Branch: a.task.Branch(), Onto: a.prev, Verified: a.verified, Base: base, Message: mergeMessage(a.goal, a.task), Attrs: a.goal.RootBaseOf(a.root),
	})
	switch {
	case errors.Is(err, ErrForkMoved):
		return MergeResult{}, forkReport(a), nil
	case errors.Is(err, ErrUnrelatedHistory):
		return MergeResult{}, unrelatedReport(a), nil
	case err != nil:
		return MergeResult{}, "", fmt.Errorf("integrate: merge the task branch: %w", err)
	case result.Conflicted():
		return result, conflictReport(a, result), nil
	}
	return result, "", nil
}
