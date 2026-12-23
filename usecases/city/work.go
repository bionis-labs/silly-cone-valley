package city

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	FlagFor    = 14 * 24 * time.Hour
	MaxSites   = 2000
	WorkBudget = 10 * time.Second

	readsAtOnce = 4
	keptAnswers = 1024
)

type Phase string

const (
	PhaseBuilding Phase = "building"
	PhaseChecking Phase = "checking"
	PhaseDone     Phase = "done"
)

type Site struct {
	Path    string
	Kind    domain.ChangeKind
	Phase   Phase
	Size    int64
	Task    domain.TaskID
	Goal    domain.GoalID
	Persona domain.PersonaID
}

type RootWork struct {
	Root      domain.RootID
	Commit    string
	Sites     []Site
	Truncated bool
}

type Board interface {
	Board(ctx context.Context) (task.Snapshot, error)
}

type FolderWork interface {
	FolderChanges(ctx context.Context, t domain.Task, root domain.Root, skip func(path string) bool) (domain.FolderChanges, error)
}

func (s *Service) WithWork(board Board, folders FolderWork) *Service {
	s.board, s.folderWork = board, folders
	return s
}

func (s *Service) WithLogger(log *slog.Logger) *Service {
	s.log = log
	return s
}

type reading struct {
	project domain.ProjectID
	root    domain.RootID
	task    domain.TaskID
}

type readings struct {
	project domain.ProjectID
	mu      sync.Mutex
	failed  map[reading]error
}

func (r *readings) note(root domain.RootID, task domain.TaskID, err error) {
	key := reading{project: r.project, root: root, task: task}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed[key] = cmp.Or(r.failed[key], err)
}

func (s *Service) report(ctx context.Context, seen *readings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, err := range seen.failed {
		switch {
		case err == nil:
			delete(s.warned, key)
		case !s.warned[key]:
			s.warned[key] = true
			s.log.WarnContext(ctx, "city: work could not be read", "project", key.project.String(), "root", key.root.String(), "task", key.task.String(), "error", err)
		}
	}
}

type landed struct {
	goal  domain.Goal
	tasks []domain.Task
}

type answerKey struct {
	root       string
	base, head domain.GitHash
}

func (s *Service) WorkOf(ctx context.Context, id domain.ProjectID) ([]RootWork, error) {
	project, err := s.projects.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, WorkBudget)
	defer cancel()
	board, err := s.board.Board(ctx)
	if err != nil {
		return nil, fmt.Errorf("city: work of %s: %w", id, err)
	}
	newest := func(a, b domain.TaskID) int {
		return cmp.Or(board.StateSince[b].Compare(board.StateSince[a]), cmp.Compare(b, a))
	}
	open := openTasks(board, id)
	slices.SortFunc(open, func(a, b domain.Task) int { return newest(a.ID(), b.ID()) })
	finished := landedWork(board, id, s.now())
	for _, unit := range finished {
		slices.SortFunc(unit.tasks, func(a, b domain.Task) int { return newest(b.ID(), a.ID()) })
	}
	roots := make([]RootWork, 0, len(project.Roots()))
	seen := &readings{project: id, failed: map[reading]error{}}
	for _, root := range project.Roots() {
		here := slices.DeleteFunc(slices.Clone(open), func(t domain.Task) bool {
			return !slices.ContainsFunc(project.RootsFor(t.Kind()), func(r domain.Root) bool { return r.ID() == root.ID() })
		})
		out := RootWork{Root: root.ID()}
		if root.IsFolder() {
			out.Sites, out.Truncated = s.folderSites(ctx, root, here, seen)
		} else {
			out.Sites = s.worktreeSites(ctx, root, here, seen)
			if head, flags, err := s.checkout(ctx, root, finished, out.Sites, seen); err == nil {
				out.Commit, out.Sites = head.String(), append(out.Sites, flags...)
			}
		}
		if len(out.Sites) > MaxSites {
			slices.SortFunc(out.Sites, func(a, b Site) int {
				return cmp.Or(compareBool(a.Phase == PhaseDone, b.Phase == PhaseDone), newest(a.Task, b.Task), cmp.Compare(a.Path, b.Path))
			})
			out.Sites, out.Truncated = out.Sites[:MaxSites], true
		}
		slices.SortFunc(out.Sites, func(a, b Site) int { return cmp.Or(cmp.Compare(a.Path, b.Path), newest(a.Task, b.Task)) })
		roots = append(roots, out)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("city: work of %s: %w", id, err)
	}
	s.report(ctx, seen)
	return roots, nil
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func phaseOf(state domain.TaskState) (Phase, bool) {
	switch state {
	case domain.TaskStateActive, domain.TaskStateReady, domain.TaskStateChangesRequested, domain.TaskStateFrozen:
		return PhaseBuilding, true
	case domain.TaskStateVerifying:
		return PhaseChecking, true
	case domain.TaskStateVerified:
		return PhaseDone, true
	}
	return "", false
}

func openTasks(board task.Snapshot, id domain.ProjectID) []domain.Task {
	var open []domain.Task
	for _, t := range board.Tasks {
		if _, ok := phaseOf(t.State()); ok && t.ProjectID() == id && !t.Pin().IsZero() && t.Kind() != domain.KindResearch {
			open = append(open, t)
		}
	}
	return open
}

func landedWork(board task.Snapshot, id domain.ProjectID, now time.Time) []landed {
	inTime := func(at time.Time, stored bool) bool { return stored && now.Sub(at) < FlagFor }
	goals := map[domain.GoalID]domain.Goal{}
	for _, g := range board.Goals {
		switch g.State() {
		case domain.GoalStateRunning, domain.GoalStateReadyToShip:
			goals[g.ID()] = g
		case domain.GoalStateShipped:
			if at, ok := board.GoalSince[g.ID()]; inTime(at, ok) {
				goals[g.ID()] = g
			}
		}
	}
	var units []landed
	ofGoal := map[domain.GoalID]int{}
	for _, t := range board.Tasks {
		if t.ProjectID() != id || t.State() != domain.TaskStateDone || t.Kind() == domain.KindResearch {
			continue
		}
		if !t.InGoal() {
			if at, ok := board.StateSince[t.ID()]; inTime(at, ok) {
				units = append(units, landed{tasks: []domain.Task{t}})
			}
			continue
		}
		goal, ok := goals[t.GoalID()]
		if !ok {
			continue
		}
		at, seen := ofGoal[goal.ID()]
		if !seen {
			at, ofGoal[goal.ID()] = len(units), len(units)
			units = append(units, landed{goal: goal})
		}
		units[at].tasks = append(units[at].tasks, t)
	}
	return units
}

func each(n int, do func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, readsAtOnce)
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			do(i)
		})
	}
	wg.Wait()
}

func (s *Service) worktreeSites(ctx context.Context, root domain.Root, open []domain.Task, seen *readings) []Site {
	if len(open) == 0 {
		return []Site{}
	}
	prefix, err := s.repositories.Within(ctx, root.Repository().String())
	seen.note(root.ID(), "", err)
	if err != nil {
		return []Site{}
	}
	changes := make([][]Change, len(open))
	each(len(open), func(i int) {
		t := open[i]
		base := t.Pin().Base(root.ID())
		if base == (domain.GitHash{}) {
			return
		}
		dir := filepath.Join(root.Repository().TaskWorktree(t.ID()), prefix)
		got, err := s.repositories.Uncommitted(ctx, dir, base)
		seen.note(root.ID(), t.ID(), err)
		if err == nil {
			changes[i] = got
		}
	})
	sites := []Site{}
	for i, t := range open {
		phase, _ := phaseOf(t.State())
		for _, c := range changes[i] {
			if !Skipped(c.Path) {
				sites = append(sites, Site{Path: c.Path, Kind: c.Kind, Phase: phase, Size: c.Size, Task: t.ID(), Goal: t.GoalID(), Persona: t.Persona()})
			}
		}
	}
	return sites
}

func (s *Service) folderSites(ctx context.Context, root domain.Root, open []domain.Task, seen *readings) ([]Site, bool) {
	open = slices.DeleteFunc(open, func(t domain.Task) bool {
		phase, _ := phaseOf(t.State())
		return phase == PhaseDone
	})
	changed := make([]domain.FolderChanges, len(open))
	each(len(open), func(i int) {
		got, err := s.folderWork.FolderChanges(ctx, open[i], root, Skipped)
		seen.note(root.ID(), open[i].ID(), err)
		if err == nil {
			changed[i] = got
		}
	})
	phase := PhaseChecking
	for _, t := range open {
		if p, _ := phaseOf(t.State()); p == PhaseBuilding {
			phase = PhaseBuilding
		}
	}
	sites, truncated, listed := []Site{}, false, map[string]bool{}
	sizes := map[string]int64{}
	if slices.ContainsFunc(changed, func(c domain.FolderChanges) bool { return !c.IsZero() }) {
		scan, err := s.folders.Walk(ctx, root.Repository().String(), 0, MaxFiles)
		seen.note(root.ID(), "", err)
		if err == nil {
			for _, file := range scan.Files {
				sizes[file.Path] = file.Size
			}
		}
	}
	for i, t := range open {
		truncated = truncated || changed[i].Left > 0
		for _, c := range changed[i].FileChanges() {
			if listed[c.Path] {
				continue
			}
			listed[c.Path] = true
			site := Site{Path: c.Path, Kind: c.Kind, Phase: phase}
			if c.Kind != domain.ChangeDeleted {
				site.Size = sizes[c.Path]
			}
			if len(open) == 1 {
				site.Task, site.Goal, site.Persona = t.ID(), t.GoalID(), t.Persona()
			}
			sites = append(sites, site)
		}
	}
	return sites, truncated
}

type finishedFile struct {
	existed bool
	last    Change
	task    domain.Task
}

type unitFiles struct {
	goal   domain.GoalID
	before domain.GitHash
	files  map[string]finishedFile
	moved  map[string]bool
}

func (s *Service) checkout(ctx context.Context, root domain.Root, finished []landed, open []Site, seen *readings) (domain.GitHash, []Site, error) {
	dir := root.Repository().String()
	head, err := s.repositories.HeadOf(ctx, dir)
	if err != nil {
		seen.note(root.ID(), "", err)
		return head, nil, err
	}
	units := make([]unitFiles, len(finished))
	each(len(finished), func(i int) { units[i] = s.unitFiles(ctx, dir, root.ID(), head, finished[i], seen) })
	if !slices.ContainsFunc(units, func(u unitFiles) bool { return len(u.files) > 0 }) {
		seen.note(root.ID(), "", nil)
		return head, nil, nil
	}
	uncommitted, err := s.repositories.Uncommitted(ctx, dir, head)
	seen.note(root.ID(), "", err)
	if err != nil {
		return head, nil, err
	}
	skip := map[string]bool{}
	for _, c := range uncommitted {
		skip[c.Path] = true
	}
	for _, site := range open {
		skip[site.Path] = true
	}
	var sites []Site
	for _, u := range units {
		for path, f := range u.files {
			if skip[path] || u.moved[path] || Skipped(path) {
				continue
			}
			site := Site{Path: path, Phase: PhaseDone, Task: f.task.ID(), Goal: u.goal, Persona: f.task.Persona()}
			switch exists := f.last.Kind != domain.ChangeDeleted; {
			case f.existed && exists:
				site.Kind, site.Size = domain.ChangeModified, f.last.Size
			case exists:
				site.Kind, site.Size = domain.ChangeAdded, f.last.Size
			case f.existed:
				site.Kind = domain.ChangeDeleted
			default:
				continue
			}
			sites = append(sites, site)
		}
	}
	return head, sites, nil
}

func (s *Service) unitFiles(ctx context.Context, dir string, root domain.RootID, head domain.GitHash, unit landed, seen *readings) unitFiles {
	out := unitFiles{goal: unit.goal.ID(), before: unit.goal.RootBaseOf(root), files: map[string]finishedFile{}, moved: map[string]bool{}}
	for _, t := range unit.tasks {
		base, commit := t.Pin().Base(root), t.Delivery().Of(root).Commit()
		if base == (domain.GitHash{}) || commit == (domain.GitHash{}) {
			continue
		}
		changes, err := s.committed(ctx, dir, base, commit)
		seen.note(root, t.ID(), err)
		if err != nil {
			continue
		}
		out.before = cmp.Or(out.before, base)
		for _, c := range changes {
			file, known := out.files[c.Path]
			if !known {
				file.existed = c.Kind != domain.ChangeAdded
			}
			file.last, file.task = c, t
			out.files[c.Path] = file
		}
	}
	if len(out.files) == 0 {
		return out
	}
	moved, err := s.committed(ctx, dir, out.before, head)
	seen.note(root, unit.tasks[0].ID(), err)
	if err != nil {
		return unitFiles{}
	}
	for _, c := range moved {
		out.moved[c.Path] = true
	}
	return out
}

func (s *Service) committed(ctx context.Context, root string, base, head domain.GitHash) ([]Change, error) {
	key := answerKey{root: root, base: base, head: head}
	s.mu.Lock()
	got, ok := s.answers[key]
	s.mu.Unlock()
	if ok {
		return got, nil
	}
	got, err := s.repositories.Committed(ctx, root, base, head)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for old := range s.answers {
		if len(s.answers) < keptAnswers {
			break
		}
		delete(s.answers, old)
	}
	s.answers[key] = got
	return got, nil
}
