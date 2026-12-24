package goal

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type RootRepo struct {
	Root string
	Repo string
}

type ListedIssue struct {
	domain.Issue
	Goal string
}

type IssueList struct {
	Repos   []RootRepo
	Issues  []ListedIssue
	Failure string
}

func (s *Service) Issues(ctx context.Context, projectID string) (IssueList, error) {
	pid, err := domain.ParseProjectID(projectID)
	if err != nil {
		return IssueList{}, err
	}
	project, err := s.store.GetProject(ctx, pid)
	if err != nil {
		return IssueList{}, err
	}
	list := IssueList{Repos: []RootRepo{}, Issues: []ListedIssue{}}
	var found []domain.Issue
	var failures []string
	read := map[string]bool{}
	for _, root := range project.Roots() {
		repo, ok := domain.GitHubRepo(s.remoteOf(ctx, root))
		if !ok {
			continue
		}
		list.Repos = append(list.Repos, RootRepo{Root: root.ID().String(), Repo: repo})
		if read[strings.ToLower(repo)] {
			continue
		}
		read[strings.ToLower(repo)] = true
		issues, err := s.readIssues(ctx, repo)
		if err != nil {
			if !slices.Contains(failures, err.Error()) {
				failures = append(failures, err.Error())
			}
			continue
		}
		found = append(found, issues...)
	}
	list.Failure = strings.Join(failures, " ")
	board, err := s.store.Board(ctx)
	if err != nil {
		return IssueList{}, err
	}
	domain.NewestIssuesFirst(found)
	for _, issue := range found {
		listed := ListedIssue{Issue: issue}
		if g, ok := unfinishedOn(board.Goals, issue.Ref); ok {
			listed.Goal = g.ID().String()
		}
		list.Issues = append(list.Issues, listed)
	}
	return list, nil
}

func (s *Service) SubmitFromIssue(ctx context.Context, projectID, brief, address string) (GoalView, error) {
	issue, err := domain.ParseIssueAddress(address)
	if err != nil {
		return GoalView{}, err
	}
	pid, err := domain.ParseProjectID(projectID)
	if err != nil {
		return GoalView{}, err
	}
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return GoalView{}, err
	}
	project, err := s.store.GetProject(ctx, pid)
	if err != nil {
		return GoalView{}, err
	}
	if !slices.ContainsFunc(project.Roots(), func(root domain.Root) bool { return issue.In(s.remoteOf(ctx, root)) }) {
		return GoalView{}, refusal("No repository of this project is %s on GitHub. Choose the project that has it.", issue.Repo)
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		return GoalView{}, err
	}
	if g, ok := unfinishedOn(board.Goals, issue); ok {
		return s.view(ctx, g)
	}
	return s.submitIn(ctx, project, parsed, origin{issue: issue})
}

func (s *Service) readIssues(ctx context.Context, repo string) ([]domain.Issue, error) {
	if s.issues == nil {
		return nil, errors.New("GitHub cannot be reached from here.")
	}
	return s.issues.OpenIssues(ctx, repo)
}

func (s *Service) remoteOf(ctx context.Context, root domain.Root) string {
	if root.IsFolder() {
		return ""
	}
	remote, err := s.repos.Remote(ctx, root.Repository())
	if err != nil {
		return ""
	}
	return remote
}

func unfinishedOn(goals []domain.Goal, issue domain.IssueRef) (domain.Goal, bool) {
	for _, g := range goals {
		if !g.State().Terminal() && g.Issue().Same(issue) {
			return g, true
		}
	}
	return domain.Goal{}, false
}
