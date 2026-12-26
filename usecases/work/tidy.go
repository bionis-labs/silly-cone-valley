package work

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type Retirement struct {
	Dir    string
	Keep   string
	Always bool
	Branch domain.Branch
	Report string
}

type KeptRef struct {
	Name      string
	Commit    domain.GitHash
	Committed time.Time
}

type Tidier interface {
	Worktrees(ctx context.Context, repository domain.Repository) ([]string, error)
	Branches(ctx context.Context, repository domain.Repository) ([]domain.Branch, error)
	Retire(ctx context.Context, repository domain.Repository, r Retirement) error
	KeptRefs(ctx context.Context, repository domain.Repository) ([]KeptRef, error)
	DropKept(ctx context.Context, repository domain.Repository, ref KeptRef) error
	ClearAside(ctx context.Context, repository domain.Repository, before time.Time) error
	PruneLists(ctx context.Context, keep func(domain.TaskID) bool) error
	PullRequest(ctx context.Context, address string) (domain.PullRequest, error)
	RetireGoalBranch(ctx context.Context, repository domain.Repository, branch domain.Branch, merged domain.GitHash) (bool, error)
}

func (s *Service) WithTidier(tidier Tidier) *Service {
	s.tidier = tidier
	return s
}

func finished(t domain.Task) bool {
	return t.State() == domain.TaskStateDone || t.State() == domain.TaskStateCancelled
}

func (s *Service) Tidy(ctx context.Context, atStart bool) error {
	if s.tidier == nil {
		return nil
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range board.Projects {
		errs = append(errs, s.tidyProject(ctx, p, atStart))
	}
	errs = append(errs, s.pruneLists(ctx, board))
	return errors.Join(errs...)
}

func (s *Service) pruneLists(ctx context.Context, board task.Snapshot) error {
	open := map[domain.TaskID]bool{}
	for _, t := range board.Tasks {
		open[t.ID()] = !finished(t)
	}
	return s.tidier.PruneLists(ctx, func(id domain.TaskID) bool { return open[id] })
}

func (s *Service) TidyProject(ctx context.Context, project domain.ProjectID) {
	if s.tidier == nil {
		return
	}
	board, err := s.store.Board(ctx)
	if err == nil {
		i := slices.IndexFunc(board.Projects, func(p domain.Project) bool { return p.ID() == project })
		if i >= 0 {
			err = s.tidyProject(ctx, board.Projects[i], false)
		}
		err = errors.Join(err, s.pruneLists(ctx, board))
	}
	if err != nil {
		s.settings.Logger.Warn("work: the worktrees of finished tasks could not all be removed", "project", project.String(), "error", err)
	}
}

func (s *Service) TidyRemovedRoot(ctx context.Context, project domain.ProjectID, root domain.Root) {
	if s.tidier == nil || root.IsFolder() {
		return
	}
	if err := s.tidyRoot(ctx, project, root, false, true); err != nil {
		s.settings.Logger.Warn("work: the leftovers of a removed root could not all be removed", "project", project.String(), "repository", root.Repository().String(), "error", err)
	}
}

func (s *Service) tidyProject(ctx context.Context, p domain.Project, atStart bool) error {
	var errs []error
	for _, root := range p.KnownRoots() {
		if !root.IsFolder() {
			errs = append(errs, s.tidyRoot(ctx, p.ID(), root, atStart, root.Removed()))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) tidyRoot(ctx context.Context, project domain.ProjectID, root domain.Root, atStart, removed bool) error {
	repository := root.Repository()
	dirs, err := s.tidier.Worktrees(ctx, repository)
	if err != nil {
		return err
	}
	branches, err := s.tidier.Branches(ctx, repository)
	if err != nil {
		return err
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		return err
	}
	known := map[domain.TaskID]bool{}
	var errs []error
	for _, t := range board.Tasks {
		known[t.ID()] = true
		if t.ProjectID() != project {
			continue
		}
		if retire, ok := retirementOf(t, repository, dirs, branches, removed); ok {
			errs = append(errs, s.tidier.Retire(ctx, repository, retire))
		}
	}
	for _, dir := range dirs {
		owner := domain.WorktreeOwnerOf(filepath.Base(dir))
		switch {
		case owner.Task != "":
			if !known[owner.Task] {
				errs = append(errs, s.tidier.Retire(ctx, repository, Retirement{Dir: dir, Keep: domain.KeptRef(owner.Task), Always: true, Branch: owner.Task.Branch()}))
			}
		case owner.Goal != "":
			if goalOver(board.Goals, owner.Goal) {
				errs = append(errs, s.tidier.Retire(ctx, repository, Retirement{Dir: dir}))
			}
		case atStart:
			errs = append(errs, s.tidier.Retire(ctx, repository, Retirement{Dir: dir}))
		}
	}
	s.retireMergedGoalBranches(project, root, branches, board.Goals)
	errs = append(errs, s.prune(ctx, repository, board))
	return errors.Join(errs...)
}

func (s *Service) retireMergedGoalBranches(project domain.ProjectID, root domain.Root, branches []domain.Branch, goals []domain.Goal) {
	var shipped []domain.Goal
	for _, g := range goals {
		if _, ask := g.ShippedPullRequest(root.ID()); ask && g.ProjectID() == project && slices.Contains(branches, g.Branch()) {
			shipped = append(shipped, g)
		}
	}
	if len(shipped) == 0 {
		return
	}
	s.group.Go(func() {
		for _, g := range shipped {
			s.retireIfMerged(s.ctx, root, g)
		}
	})
}

func (s *Service) retireIfMerged(ctx context.Context, root domain.Root, g domain.Goal) {
	address, _ := g.ShippedPullRequest(root.ID())
	log := s.settings.Logger.With("branch", g.Branch().String(), "repository", root.Repository().String())
	pr, err := s.tidier.PullRequest(ctx, address)
	if err != nil {
		log.Info("work: the pull request of a pushed goal could not be read, so its local branch stays", "error", err)
		return
	}
	if !pr.Merged() {
		return
	}
	deleted, err := s.tidier.RetireGoalBranch(ctx, root.Repository(), g.Branch(), pr.Head())
	switch {
	case err != nil:
		log.Info("work: the local branch of a merged pull request stays", "error", err)
	case deleted:
		log.Info("work: deleted the local branch of a goal, its pull request was merged")
	}
}

func (s *Service) prune(ctx context.Context, repository domain.Repository, board task.Snapshot) error {
	cutoff := s.env.Now().Add(-domain.KeptFor)
	errs := []error{s.tidier.ClearAside(ctx, repository, cutoff)}
	refs, err := s.tidier.KeptRefs(ctx, repository)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	tasks := map[domain.TaskID]domain.Task{}
	for _, t := range board.Tasks {
		tasks[t.ID()] = t
	}
	for _, ref := range refs {
		if expired(ref, tasks, board.StateSince, cutoff) {
			errs = append(errs, s.tidier.DropKept(ctx, repository, ref))
		}
	}
	return errors.Join(errs...)
}

func expired(ref KeptRef, tasks map[domain.TaskID]domain.Task, since map[domain.TaskID]time.Time, cutoff time.Time) bool {
	id, _ := domain.KeptTaskOf(ref.Name)
	t, known := tasks[id]
	return known && finished(t) && since[id].Before(cutoff) && ref.Committed.Before(cutoff)
}

func retirementOf(t domain.Task, repository domain.Repository, dirs []string, branches []domain.Branch, removed bool) (Retirement, bool) {
	dir := repository.TaskWorktree(t.ID())
	hasDir, hasBranch := slices.Contains(dirs, dir), slices.Contains(branches, t.Branch())
	unstarted := removed && t.Pin().IsZero()
	if !finished(t) && !unstarted || (!hasDir && !hasBranch) {
		return Retirement{}, false
	}
	retire := Retirement{Branch: t.Branch()}
	if hasDir {
		retire.Dir = dir
	}
	if !finished(t) {
		return retire, true
	}
	retire.Keep, retire.Always = domain.KeptRef(t.ID()), t.State() == domain.TaskStateCancelled && t.Kind().InRepository()
	if hasBranch && t.Kind() == domain.KindResearch {
		retire.Report = domain.ReportRef(t.ID())
	}
	return retire, true
}

func goalOver(goals []domain.Goal, id domain.GoalID) bool {
	i := slices.IndexFunc(goals, func(g domain.Goal) bool { return g.ID() == id })
	return i < 0 || goals[i].State() == domain.GoalStateShipped || goals[i].State() == domain.GoalStateCancelled
}
