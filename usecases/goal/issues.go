package goal

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const readsAtOnce = 4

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
	More    bool
}

func (s *Service) IssueRepos(ctx context.Context, projectID string) (IssueList, error) {
	pid, err := domain.ParseProjectID(projectID)
	if err != nil {
		return IssueList{}, err
	}
	project, err := s.store.GetProject(ctx, pid)
	if err != nil {
		return IssueList{}, err
	}
	list := IssueList{Repos: []RootRepo{}, Issues: []ListedIssue{}}
	for _, root := range project.Roots() {
		if repo, ok := domain.GitHubRepo(s.remoteOf(ctx, root)); ok {
			list.Repos = append(list.Repos, RootRepo{Root: root.ID().String(), Repo: repo})
		}
	}
	return list, nil
}

func (s *Service) Issues(ctx context.Context, projectID string) (IssueList, error) {
	list, err := s.IssueRepos(ctx, projectID)
	if err != nil {
		return IssueList{}, err
	}
	var repos []string
	for _, root := range list.Repos {
		if !slices.ContainsFunc(repos, func(other string) bool { return strings.EqualFold(other, root.Repo) }) {
			repos = append(repos, root.Repo)
		}
	}
	var found []domain.Issue
	var failures []string
	for _, read := range s.readAll(ctx, repos) {
		if read.err != nil {
			if !slices.Contains(failures, read.err.Error()) {
				failures = append(failures, read.err.Error())
			}
			continue
		}
		list.More = list.More || len(read.issues) == domain.MaxListedIssues
		found = append(found, read.issues...)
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
		view, err := s.view(ctx, g)
		view.Existing = true
		return view, err
	}
	return s.submitIn(ctx, project, parsed, origin{issue: issue})
}

type repoIssues struct {
	issues []domain.Issue
	err    error
}

func (s *Service) readAll(ctx context.Context, repos []string) []repoIssues {
	read := make([]repoIssues, len(repos))
	slots := make(chan struct{}, readsAtOnce)
	var wg sync.WaitGroup
	for i, repo := range repos {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			read[i].issues, read[i].err = s.readIssues(ctx, repo)
		})
	}
	wg.Wait()
	return read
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
