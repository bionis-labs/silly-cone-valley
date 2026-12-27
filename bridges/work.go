package bridges

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/drivers/folderlist"
	"github.com/bionis-labs/silly-cone-valley/drivers/githost"
	"github.com/bionis-labs/silly-cone-valley/drivers/gitrepo"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/recheck"
	"github.com/bionis-labs/silly-cone-valley/usecases/review"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/schedule"
	"github.com/bionis-labs/silly-cone-valley/usecases/thread"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type workSource struct {
	git   *gitrepo.Git
	lists folderlist.Lists
}

func (s workSource) open(ctx context.Context, t domain.Task, root domain.Root, branch domain.Branch, base domain.GitHash) error {
	return s.git.OpenWorktree(ctx, gitrepo.WorktreeRequest{Repository: root.Repository(), Path: root.Repository().TaskWorktree(t.ID()), Branch: branch, Base: base})
}

func folders(place work.Place) error {
	if err := errors.Join(os.MkdirAll(place.Shared, 0o755), os.MkdirAll(place.Backup, 0o755)); err != nil {
		return fmt.Errorf("bridges: make the shared and backup folders: %w", err)
	}
	return nil
}

func (s workSource) prepareResearch(ctx context.Context, t domain.Task, p domain.Project, goal domain.Goal) (work.Prepared, error) {
	base, err := s.git.PrepareResearch(ctx, gitrepo.ResearchRequest{Repository: p.Home().Repository(), Task: t.ID(), Base: t.Pin().Base("")})
	if err != nil {
		return work.Prepared{}, err
	}
	tip, err := s.researchView(ctx, t, p, goal)
	if err != nil {
		return work.Prepared{}, err
	}
	if err := s.open(ctx, t, p.Home(), domain.Branch{}, tip); err != nil {
		return work.Prepared{}, err
	}
	place := work.PlaceOf(t, p)
	if err := folders(place); err != nil {
		return work.Prepared{}, err
	}
	return work.Prepared{Root: place.Worktree, Pin: domain.NewPin([]domain.RootCommit{{Root: p.Home().ID(), Commit: base}})}, nil
}

func (s workSource) researchView(ctx context.Context, t domain.Task, p domain.Project, goal domain.Goal) (domain.GitHash, error) {
	if !t.InGoal() {
		return s.git.BaseCommit(ctx, p.Home().Repository(), p.Home().Branch())
	}
	branches, err := s.git.Branches(ctx, p.Home().Repository())
	if err != nil {
		return domain.GitHash{}, err
	}
	if !slices.Contains(branches, goal.Branch()) {
		return goal.RootBase(), nil
	}
	tip, err := s.git.Tip(ctx, p.Home().Repository().String(), goal.Branch())
	return tip.Commit(), err
}

func (s workSource) BaseCommit(ctx context.Context, root domain.Root) (domain.GitHash, error) {
	return s.git.BaseCommit(ctx, root.Repository(), root.Branch())
}

func (s workSource) startAt(ctx context.Context, t domain.Task, root domain.Root, goal domain.Goal) (domain.GitHash, error) {
	if !t.InGoal() {
		return s.git.BaseCommit(ctx, root.Repository(), root.Branch())
	}
	dir, err := s.git.OpenGoalBranch(ctx, goal.Branch(), root.Repository(), goal.RootBaseOf(root.ID()))
	if err != nil {
		return domain.GitHash{}, err
	}
	tip, err := s.git.Tip(ctx, dir, goal.Branch())
	return tip.Commit(), err
}

func (s workSource) CommitReport(ctx context.Context, t domain.Task, p domain.Project, author domain.Persona, report string) (domain.Subject, error) {
	root := p.Home().Repository().String()
	tip, err := s.git.Head(ctx, root, t.Branch())
	if err != nil {
		return domain.Subject{}, err
	}
	return s.git.CommitFile(ctx, gitrepo.FileCommit{
		Root: root, Branch: t.Branch(), Parent: tip.Commit(), Path: domain.ResearchReportFile, Content: report,
		Message: "research: " + domain.FlatLine(t.Contract().Title().String()), AuthorName: author.Name().String(), AuthorEmail: author.ID().String() + "@scv.local",
	})
}

func (s workSource) Prepare(ctx context.Context, t domain.Task, p domain.Project, _ domain.Persona, goal domain.Goal) (work.Prepared, error) {
	if t.Kind() == domain.KindResearch {
		return s.prepareResearch(ctx, t, p, goal)
	}
	var bases, missing []domain.RootCommit
	for _, root := range p.RootsOf(t) {
		if root.IsFolder() {
			base, err := s.prepareFolder(ctx, t, root, root.ID() == p.Home().ID())
			if err != nil {
				return work.Prepared{}, err
			}
			bases = append(bases, domain.RootCommit{Root: root.ID(), Commit: base})
			continue
		}
		base := t.Pin().Base(root.ID())
		if t.Pin().IsZero() {
			if err := s.clearUnstarted(ctx, t, root); err != nil {
				return work.Prepared{}, err
			}
			var err error
			if base, err = s.startAt(ctx, t, root, goal); err != nil {
				return work.Prepared{}, err
			}
		}
		if err := s.open(ctx, t, root, t.Branch(), base); err != nil {
			return work.Prepared{}, err
		}
		if t.InGoal() && !t.Pin().IsZero() {
			var err error
			if base, err = s.startAt(ctx, t, root, goal); err != nil {
				return work.Prepared{}, err
			}
			holds, err := s.holds(ctx, t, root, base)
			if err != nil {
				return work.Prepared{}, err
			}
			if !holds {
				missing = append(missing, domain.RootCommit{Root: root.ID(), Commit: base})
			}
		}
		bases = append(bases, domain.RootCommit{Root: root.ID(), Commit: base})
	}
	place := work.PlaceOf(t, p)
	if err := folders(place); err != nil {
		return work.Prepared{}, err
	}
	return work.Prepared{Root: place.Worktree, Pin: domain.NewPin(bases), Missing: missing}, nil
}

func (s workSource) holds(ctx context.Context, t domain.Task, root domain.Root, commit domain.GitHash) (bool, error) {
	head, err := s.git.Head(ctx, root.Repository().String(), t.Branch())
	if err != nil {
		return false, err
	}
	return s.git.IsAncestor(ctx, root.Repository().String(), commit, head.Commit())
}

func (s workSource) prepareFolder(ctx context.Context, t domain.Task, root domain.Root, home bool) (domain.GitHash, error) {
	if home {
		if err := s.git.HideWorkFolder(ctx, root.Repository()); err != nil {
			return domain.GitHash{}, err
		}
	}
	if !t.Pin().IsZero() {
		if _, err := s.lists.Kept(t.ID(), root.ID()); err != nil {
			return domain.GitHash{}, fmt.Errorf("bridges: the list of the folder %s from the task's first start is gone, so its changes cannot be found: %w", root.Repository(), err)
		}
		return t.Pin().Base(root.ID()), nil
	}
	before, err := folderlist.Walk(ctx, root.Repository())
	if err != nil {
		return domain.GitHash{}, err
	}
	if err := s.lists.Keep(t.ID(), root.ID(), before); err != nil {
		return domain.GitHash{}, err
	}
	return before.Digest(), nil
}

func (s workSource) folderLists(ctx context.Context, t domain.Task, root domain.Root) (domain.Manifest, domain.Manifest, error) {
	before, err := s.lists.Kept(t.ID(), root.ID())
	if err != nil {
		return domain.Manifest{}, domain.Manifest{}, err
	}
	after, err := folderlist.Walk(ctx, root.Repository())
	return before, after, err
}

func (s workSource) FolderChanges(ctx context.Context, t domain.Task, root domain.Root, skip func(path string) bool) (domain.FolderChanges, error) {
	before, after, err := s.folderLists(ctx, t, root)
	if err != nil {
		return domain.FolderChanges{}, err
	}
	return before.Without(skip).Diff(after.Without(skip)), nil
}

func (s workSource) Folder(ctx context.Context, t domain.Task, root domain.Root) (domain.RootSubject, error) {
	before, after, err := s.folderLists(ctx, t, root)
	if err != nil {
		return domain.RootSubject{}, err
	}
	changes := before.Diff(after)
	return domain.RootSubject{Root: root.ID(), Subject: domain.FolderSubject(after, changes), Changes: changes}, nil
}

func (s workSource) clearUnstarted(ctx context.Context, t domain.Task, root domain.Root) error {
	if _, err := s.git.CloseWorktree(ctx, root.Repository(), root.Repository().TaskWorktree(t.ID()), gitrepo.KeepRule{}); err != nil {
		return fmt.Errorf("bridges: clear the worktree of a task that never started: %w", err)
	}
	return s.git.DeleteBranch(ctx, root.Repository(), t.Branch())
}

func (s workSource) Head(ctx context.Context, repository domain.Repository, branch domain.Branch) (domain.Subject, error) {
	return s.git.Head(ctx, repository.String(), branch)
}

type worktreeTidier struct {
	git   *gitrepo.Git
	lists folderlist.Lists
	host  *githost.Host
}

func (t worktreeTidier) PullRequest(ctx context.Context, address string) (domain.PullRequest, error) {
	return t.host.PullRequest(ctx, address)
}

func (t worktreeTidier) RetireGoalBranch(ctx context.Context, repository domain.Repository, branch domain.Branch, merged domain.GitHash) (bool, error) {
	return t.git.RetireGoalBranch(ctx, repository, branch, merged)
}

func (t worktreeTidier) PruneLists(_ context.Context, keep func(domain.TaskID) bool) error {
	return t.lists.Prune(keep)
}

func (t worktreeTidier) Worktrees(ctx context.Context, repository domain.Repository) ([]string, error) {
	return t.git.EngineWorktrees(ctx, repository)
}

func (t worktreeTidier) Branches(ctx context.Context, repository domain.Repository) ([]domain.Branch, error) {
	return t.git.Branches(ctx, repository)
}

func (t worktreeTidier) KeptRefs(ctx context.Context, repository domain.Repository) ([]work.KeptRef, error) {
	refs, err := t.git.KeptRefs(ctx, repository)
	kept := make([]work.KeptRef, 0, len(refs))
	for _, r := range refs {
		kept = append(kept, work.KeptRef{Name: r.Name, Commit: r.Commit, Committed: r.Committed})
	}
	return kept, err
}

func (t worktreeTidier) DropKept(ctx context.Context, repository domain.Repository, ref work.KeptRef) error {
	return t.git.DropKept(ctx, repository, ref.Name, ref.Commit)
}

func (t worktreeTidier) ClearAside(_ context.Context, repository domain.Repository, before time.Time) error {
	return gitrepo.ClearAside(repository, before)
}

func (t worktreeTidier) Retire(ctx context.Context, repository domain.Repository, r work.Retirement) error {
	kept := false
	if r.Dir != "" {
		var err error
		if kept, err = t.git.CloseWorktree(ctx, repository, r.Dir, gitrepo.KeepRule{Ref: r.Keep, Always: r.Always}); err != nil {
			return err
		}
	}
	if r.Branch == (domain.Branch{}) {
		return nil
	}
	if r.Keep != "" && r.Always && !kept {
		if err := t.git.KeepBranch(ctx, repository, r.Branch, r.Keep); err != nil {
			return err
		}
	}
	if r.Report != "" {
		if err := t.git.KeepBranch(ctx, repository, r.Branch, r.Report); err != nil {
			return err
		}
	}
	return t.git.DeleteBranch(ctx, repository, r.Branch)
}

type workRuns struct {
	work.Toolbox
	runs           *run.Service
	model          string
	window         int
	researchMemory bool
}

func (w workRuns) startResearch(ctx context.Context, req work.StartRun) error {
	access, err := w.OpenResearch(ctx, req.RunID, req.Agent)
	if err != nil {
		return err
	}
	research := work.TaskRunOf(access, req.Place, req.Persona, req.TaskRuns)
	research.Model, research.Autocompact = w.model, w.window
	_, err = w.runs.StartIn(ctx, run.StartInRequest{
		RunID: req.RunID.String(), PersonaID: req.Persona.ID().String(), Workspace: req.Workspace, Prompt: req.Prompt, Detached: !w.researchMemory, Task: research,
	})
	return err
}

func (w workRuns) Start(ctx context.Context, req work.StartRun) error {
	if req.Kind == domain.KindResearch {
		return w.startResearch(ctx, req)
	}
	access, err := w.Open(ctx, req.RunID, req.Agent)
	if err != nil {
		return err
	}
	taskRun := work.TaskRunOf(access, req.Place, req.Persona, req.TaskRuns)
	taskRun.Model, taskRun.Autocompact = w.model, w.window
	_, err = w.runs.StartIn(ctx, run.StartInRequest{
		RunID: req.RunID.String(), PersonaID: req.Persona.ID().String(), Workspace: req.Workspace, Prompt: req.Prompt, Detached: req.Inputs, Task: taskRun,
	})
	return err
}

func (w workRuns) Stop(ctx context.Context, id domain.RunID) error {
	return w.runs.Stop(ctx, id.String())
}

func (w workRuns) CanStart(_ context.Context, persona domain.PersonaID) error {
	return w.runs.CanStart(persona)
}

func (w workRuns) Resume(ctx context.Context, id domain.RunID) error {
	_, err := w.runs.Resume(ctx, id.String())
	return err
}

func (w workRuns) State(ctx context.Context, id domain.RunID) (string, bool, error) {
	detail, err := w.runs.Detail(ctx, id.String(), 0, 1)
	if errors.Is(err, domain.ErrNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return detail.Run.State, true, nil
}

type reviewRuns struct {
	runs    *run.Service
	toolbox review.Toolbox
	model   string
	window  int
}

func (w reviewRuns) CanStart(_ context.Context, persona domain.PersonaID) error {
	return w.runs.CanStart(persona)
}

func (w reviewRuns) FreshSubagents(ctx context.Context, persona domain.PersonaID) bool {
	return w.runs.CapabilitiesOf(ctx, persona).Subagents
}

func (w reviewRuns) open(ctx context.Context, id domain.RunID, agent review.ResearchAgent, web domain.WebAccess) (run.GatewayAccess, error) {
	if web.Reaches() {
		return w.toolbox.OpenResearchReview(ctx, id, agent)
	}
	return w.toolbox.OpenReview(ctx, id, agent)
}

func (w reviewRuns) Start(ctx context.Context, req review.StartRun) error {
	access, err := w.open(ctx, req.RunID, req.Agent, req.Web)
	if err != nil {
		return err
	}
	_, err = w.runs.StartIn(ctx, run.StartInRequest{
		RunID: req.RunID.String(), PersonaID: req.Persona.String(), Workspace: req.Workspace, Prompt: req.Prompt, Detached: req.Detached,
		Task: run.TaskRun{Regular: true, Model: w.model, MCPConfig: access.MCPConfig, Env: access.Env, Gateway: access.Tools, Agents: w.agents(req.FreshReviewer), Autocompact: w.window}.InRoots(req.Roots),
	})
	return err
}

func (w reviewRuns) Reopen(ctx context.Context, id domain.RunID, agent review.ResearchAgent, web domain.WebAccess, freshReviewer bool) (run.TaskRun, error) {
	access, err := w.open(ctx, id, agent, web)
	if err != nil {
		return run.TaskRun{}, err
	}
	return run.TaskRun{Regular: true, MCPConfig: access.MCPConfig, Env: access.Env, Gateway: access.Tools, Agents: w.agents(freshReviewer)}, nil
}

func (w reviewRuns) agents(freshReviewer bool) []run.AgentSpec {
	if !freshReviewer {
		return nil
	}
	return []run.AgentSpec{review.FreshReviewer(w.model)}
}

func (w reviewRuns) Stop(ctx context.Context, id domain.RunID) error {
	return w.runs.Stop(ctx, id.String())
}

func (w reviewRuns) Close(id domain.RunID) { w.toolbox.Close(id) }

func (w reviewRuns) LeftReviewer(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	detail, err := w.runs.Detail(ctx, id.String(), 0, 1)
	if errors.Is(err, domain.ErrNotFound) {
		return run.TaskRun{}, false, nil
	}
	if err != nil {
		return run.TaskRun{}, false, err
	}
	workspace := detail.Run.Workspace
	if !domain.IsEngineWorktree(workspace) || !strings.HasPrefix(filepath.Base(workspace), review.LookPrefix) {
		return run.TaskRun{}, false, nil
	}
	return run.TaskRun{Regular: true}, true, nil
}

type runObservers struct {
	work     *work.Service
	review   *review.Service
	goal     *goal.Service
	schedule *schedule.Service
	recheck  *recheck.Service
	thread   *thread.Service
	lede     *hostLede
	room     *room.Service
	toolbox  interface{ Close(domain.RunID) }
}

func (o runObservers) RunEnded(id domain.RunID, outcome domain.Outcome) {
	o.work.RunEnded(id, outcome)
	o.review.RunEnded(id, outcome)
	o.goal.RunEnded(id, outcome)
	o.thread.RunEnded(id, outcome)
	o.lede.RunEnded(id, outcome)
	o.room.RunEnded(id, outcome)
	o.toolbox.Close(id)
}

func (o runObservers) RunEnding(id domain.RunID) { o.toolbox.Close(id) }

func (o runObservers) PersonaFreed(domain.PersonaID) { o.schedule.Kick() }

func (o runObservers) RunInterrupted(id domain.RunID, reason domain.InterruptReason) {
	o.review.RunInterrupted(id, reason)
	o.goal.RunInterrupted(id, reason)
	o.lede.RunInterrupted(id, reason)
	o.room.RunInterrupted(id, reason)
	o.schedule.Kick()
}

func (o runObservers) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	o.work.RunBreakerTripped(id, trip)
	o.review.RunBreakerTripped(id, trip)
	o.goal.RunBreakerTripped(id, trip)
	o.room.RunBreakerTripped(id, trip)
}

func (o runObservers) TurnCompleted(id domain.RunID) {
	o.review.TurnCompleted(id)
	o.goal.TurnCompleted(id)
	o.lede.TurnCompleted(id)
	o.room.TurnCompleted(id)
}

func (o runObservers) TurnEnded(id domain.RunID) {
	o.thread.TurnEnded(id)
	o.schedule.Kick()
}

func (o runObservers) LaneOpened() {
	o.CapChanged()
	o.recheck.LaneOpened()
}

func (o runObservers) CapChanged() {
	o.work.LaneOpened()
	o.review.LaneOpened()
	o.goal.LaneOpened()
	o.schedule.Kick()
	o.thread.LaneOpened()
	o.room.LaneOpened()
}

type taskRuns struct {
	work   *work.Service
	review *review.Service
	goal   *goal.Service
	room   *room.Service
	chat   chatRuns
}

func (t taskRuns) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	if found, ok, err := t.work.Context(ctx, id); ok || err != nil {
		return found, ok, err
	}
	if found, ok, err := t.review.Context(ctx, id); ok || err != nil {
		return found, ok, err
	}
	if found, ok, err := t.goal.Context(ctx, id); ok || err != nil {
		return found, ok, err
	}
	if found, ok, err := t.room.Context(ctx, id); ok || err != nil {
		return found, ok, err
	}
	return t.chat.Context(ctx, id)
}
