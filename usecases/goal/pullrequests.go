package goal

import (
	"context"
	"fmt"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const phaseUnknown = "unknown"

type PullRequestView struct {
	Root    string
	Address string
	Phase   string
}

func (s *Service) PullRequests(ctx context.Context, id string) ([]PullRequestView, error) {
	g, err := s.shippedGoal(ctx, id)
	if err != nil {
		return nil, err
	}
	views := []PullRequestView{}
	for _, landing := range g.Landings() {
		address := landing.Landing.PullRequest()
		if address == "" {
			continue
		}
		phase := phaseUnknown
		if s.pulls != nil {
			if found, err := s.pulls.PullRequestPhase(ctx, address); err == nil {
				phase = found
			}
		}
		views = append(views, PullRequestView{Root: landing.Root.String(), Address: address, Phase: phase})
	}
	return views, nil
}

func (s *Service) ReadyPullRequest(ctx context.Context, id, root string) error {
	address, err := s.pullRequestOf(ctx, id, root)
	if err != nil {
		return err
	}
	return refused(s.pulls.MarkPullRequestReady(ctx, address))
}

func (s *Service) MergePullRequest(ctx context.Context, id, root string) error {
	address, err := s.pullRequestOf(ctx, id, root)
	if err != nil {
		return err
	}
	return refused(s.pulls.MergePullRequest(ctx, address))
}

func (s *Service) shippedGoal(ctx context.Context, id string) (domain.Goal, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return domain.Goal{}, err
	}
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return domain.Goal{}, err
	}
	if g.State() != domain.GoalStateShipped {
		return domain.Goal{}, fmt.Errorf("%w: only a pushed goal has a pull request", domain.ErrConflict)
	}
	return g, nil
}

func (s *Service) pullRequestOf(ctx context.Context, id, root string) (string, error) {
	g, err := s.shippedGoal(ctx, id)
	if err != nil {
		return "", err
	}
	rootID, err := domain.ParseRootID(root)
	if err != nil {
		return "", err
	}
	address := domain.LandingIn(g.Landings(), rootID).PullRequest()
	if address == "" {
		return "", fmt.Errorf("%w: this goal has no pull request in the root %s", domain.ErrConflict, rootID)
	}
	if s.pulls == nil {
		return "", fmt.Errorf("%w: this engine cannot reach the git host", domain.ErrConflict)
	}
	return address, nil
}

func refused(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %s", domain.ErrConflict, strings.TrimSpace(err.Error()))
}
