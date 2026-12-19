package land

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type PullRequestView struct {
	Root    string
	Address string
	Phase   string
}

func (s *Service) PullRequests(ctx context.Context, taskID string) ([]PullRequestView, error) {
	id, err := domain.ParseTaskID(taskID)
	if err != nil {
		return nil, err
	}
	current, err := s.repo.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if current.State() != domain.TaskStateDone || len(current.Landings()) == 0 {
		return nil, fmt.Errorf("%w: only a pushed task has a pull request", domain.ErrConflict)
	}
	views := []PullRequestView{}
	for _, landing := range current.Landings() {
		address := landing.Landing.PullRequest()
		if address == "" {
			continue
		}
		phase := string(domain.PullPhaseDraft)
		if s.pulls != nil {
			if found, err := s.pulls.PullRequestPhase(ctx, address); err == nil {
				phase = found
			}
		}
		views = append(views, PullRequestView{Root: landing.Root.String(), Address: address, Phase: phase})
	}
	return views, nil
}
