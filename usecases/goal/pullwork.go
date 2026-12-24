package goal

import (
	"context"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

func (s *Service) SubmitOnPullRequest(ctx context.Context, address, brief string) (GoalView, error) {
	checks, _ := s.Checks(ctx, address)
	return s.SubmitFix(ctx, address, brief, checks)
}

func (s *Service) SubmitFix(ctx context.Context, address, brief string, checks []domain.PullCheck) (GoalView, error) {
	return s.submitOnPullRequest(ctx, address, brief, checks, false)
}

func (s *Service) FixPullRequest(ctx context.Context, address string) (GoalView, error) {
	checks, err := s.Checks(ctx, address)
	red := domain.RedOnly(checks)
	return s.submitOnPullRequest(ctx, address, domain.FixBrief(address, red), red, err == nil && len(red) == 0)
}

func (s *Service) Checks(ctx context.Context, address string) ([]domain.PullCheck, error) {
	if _, err := domain.ParsePullAddress(address); err != nil {
		return nil, err
	}
	if s.pulls == nil {
		return nil, unreachable()
	}
	return s.pulls.PullRequestChecks(ctx, address)
}

func unreachable() error {
	return &domain.ConflictError{Reason: "GitHub cannot be reached from here, so no work can start on a pull request"}
}

func (s *Service) PullRequestsInWork(ctx context.Context) ([]string, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return nil, err
	}
	var addresses []string
	for _, g := range board.Goals {
		if address := g.PullTarget().Address(); address != "" && !g.State().Terminal() {
			addresses = append(addresses, address)
		}
	}
	return addresses, nil
}

func (s *Service) submitOnPullRequest(ctx context.Context, address, brief string, failed []domain.PullCheck, noneRed bool) (GoalView, error) {
	ref, err := domain.ParsePullAddress(address)
	if err != nil {
		return GoalView{}, err
	}
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return GoalView{}, err
	}
	if s.pulls == nil {
		return GoalView{}, unreachable()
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
	if noneRed {
		return GoalView{}, refusal("%s has no red check, so there is nothing to fix", ref)
	}
	target, err := domain.ParsePullTarget(address, head.HeadBranch, root.ID())
	if err != nil {
		return GoalView{}, err
	}
	if err := s.pulls.FetchCommit(ctx, root.Repository(), target.Branch(), head.HeadCommit); err != nil {
		return GoalView{}, refused(err)
	}
	return s.submitIn(ctx, project, parsed, origin{target: target, head: head.HeadCommit, logs: domain.CheckLogsOf(failed)})
}

func checkWorkable(head domain.PullHead, ref domain.PullRef) error {
	switch {
	case !head.Open:
		return refusal("%s is not open, so there is nothing to push to", ref)
	case !head.ByViewer:
		return refusal("%s was not opened by the owner, and work is only pushed to the owner's own pull requests", ref)
	case !head.SameRepo:
		return refusal("%s comes from a fork, and work is only pushed to branches of the repository itself", ref)
	}
	return nil
}

func (s *Service) rootOfPullRequest(ctx context.Context, head domain.PullHead) (domain.Project, domain.Root, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return domain.Project{}, domain.Root{}, err
	}
	for _, g := range board.Goals {
		if !g.State().Terminal() && domain.PullKey(g.PullTarget().Address()) == domain.PullKey(head.Address) {
			return domain.Project{}, domain.Root{}, refusal("%s already has a goal in progress", head.Address)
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
	return domain.Project{}, domain.Root{}, refusal("no project has a repository whose origin is %s", head.Repo)
}

func refusal(format string, args ...any) error {
	return &domain.ConflictError{Reason: fmt.Sprintf(format, args...)}
}
