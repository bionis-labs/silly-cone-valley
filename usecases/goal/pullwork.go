package goal

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) SubmitOnPullRequest(ctx context.Context, address, brief string) (GoalView, error) {
	ref, err := domain.ParsePullAddress(address)
	if err != nil {
		return GoalView{}, err
	}
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return GoalView{}, err
	}
	if s.pulls == nil {
		return GoalView{}, fmt.Errorf("%w: this engine cannot reach the git host", domain.ErrConflict)
	}
	head, err := s.pulls.PullRequestHead(ctx, address)
	if err != nil {
		return GoalView{}, refused(err)
	}
	if err := checkWorkable(head, ref); err != nil {
		return GoalView{}, err
	}
	project, root, err := s.rootOfPullRequest(ctx, head)
	if err != nil {
		return GoalView{}, err
	}
	target, err := domain.ParsePullTarget(address, head.HeadBranch, root.ID())
	if err != nil {
		return GoalView{}, err
	}
	if err := s.pulls.FetchCommit(ctx, root.Repository(), target.Branch(), head.HeadCommit); err != nil {
		return GoalView{}, refused(err)
	}
	return s.submitIn(ctx, project, parsed, target, head.HeadCommit, scheduled{})
}

func checkWorkable(head domain.PullHead, ref domain.PullRef) error {
	switch {
	case !head.Open:
		return fmt.Errorf("%w: %s is not open, so there is nothing to push to", domain.ErrConflict, ref)
	case !head.ByViewer:
		return fmt.Errorf("%w: %s was not opened by the owner, and work is only pushed to the owner's own pull requests", domain.ErrConflict, ref)
	case !head.SameRepo:
		return fmt.Errorf("%w: %s comes from a fork, and work is only pushed to branches of the repository itself", domain.ErrConflict, ref)
	}
	return nil
}

func (s *Service) rootOfPullRequest(ctx context.Context, head domain.PullHead) (domain.Project, domain.Root, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return domain.Project{}, domain.Root{}, err
	}
	for _, g := range board.Goals {
		if !g.State().Terminal() && g.PullTarget().Address() == head.Address {
			return domain.Project{}, domain.Root{}, fmt.Errorf("%w: %s already has a goal in progress", domain.ErrConflict, head.Address)
		}
	}
	for _, project := range board.Projects {
		for _, root := range project.Roots() {
			if root.IsFolder() {
				continue
			}
			if remote, err := s.repos.Remote(ctx, root.Repository()); err == nil && head.LivesAt(remote) {
				return project, root, nil
			}
		}
	}
	return domain.Project{}, domain.Root{}, fmt.Errorf("%w: no project has a repository whose origin is %s", domain.ErrConflict, head.Repo)
}
