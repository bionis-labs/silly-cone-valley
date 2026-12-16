package review

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	maxSiblings         = 30
	maxPathsPerSibling  = 40
	maxOverlaps         = 50
	maxChangedFilesSeen = 200
)

func (s *Service) RunEnded(id domain.RunID, outcome domain.Outcome) {
	if sess, ok := s.sessionOf(id); ok {
		if outcome == domain.OutcomeStartFailed {
			sess.processStopped()
		}
		sess.end()
	}
	s.wake()
}

func (s *Service) RunInterrupted(id domain.RunID, _ domain.InterruptReason) {
	if sess, ok := s.sessionOf(id); ok {
		sess.processStopped()
	}
	s.wake()
}

func (s *Service) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	if sess, ok := s.sessionOf(id); ok && trip.Action != domain.BreakerSteer {
		sess.markBreaker(trip.StopReason())
	}
}

func (s *Service) TurnCompleted(id domain.RunID) {
	if sess, ok := s.sessionOf(id); ok {
		sess.end()
	}
}

func (s *Service) LaneOpened() { s.wake() }

func (s *Service) wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.woken)
	s.woken = make(chan struct{})
}

func (s *Service) waiter() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.woken
}

func (s *Service) sessionOf(id domain.RunID) (*session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.live[id]
	return sess, ok
}

func (s *Service) TaskOfRun(id domain.RunID) (domain.TaskID, bool) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return "", false
	}
	return sess.req.Task.ID(), true
}

func (s *Service) liveSession(id domain.RunID) (*session, error) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return nil, fmt.Errorf("%w: run %s is not reviewing a submission", domain.ErrNotFound, id)
	}
	return sess, nil
}

func (s *Service) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	if sess, ok := s.sessionOf(id); ok {
		reopened, err := s.runs.Reopen(ctx, id, s, sess.research.web, !detachedFor(sess.req.Task))
		return reopened.InRoots(sess.roots), err == nil, err
	}
	left, reviewer, err := s.runs.LeftReviewer(ctx, id)
	if err != nil || !reviewer {
		return run.TaskRun{}, false, err
	}
	return left, true, nil
}

func detachedFor(t domain.Task) bool { return t.Kind() == domain.KindResearch }

func FreshReviewer(model string) run.AgentSpec {
	return run.AgentSpec{
		Name:        domain.FreshReviewerName,
		Description: "Reviews one submission with no memory of earlier reviews. Reads the checkout and reports what it finds, with a path and a line for each point.",
		Prompt:      "You are a reviewer with no memory of earlier work. Read the files you are told to read and judge them only on what is in front of you. You cannot run code and you cannot change anything. Report each problem with the path, the line and a short quote of the code, and say plainly when you found none. Do not guess about code you did not open.",
		Model:       model,
		Tools:       []string{domain.ToolRead, domain.ToolGrep, domain.ToolGlob},
	}
}

func (s *Service) Verdict(ctx context.Context, id domain.RunID, in domain.VerdictInput) (VerdictAck, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return VerdictAck{}, err
	}
	if err := sess.alreadyAccepted(); err != nil {
		return VerdictAck{}, err
	}
	if strings.TrimSpace(in.Reasoning) == "" {
		return VerdictAck{}, fmt.Errorf("%w: reasoning is required: explain in a few sentences what you checked in each category and why the verdict follows, and for a request for changes say exactly what the builder must do", domain.ErrInvalid)
	}
	checked, unplaced, err := s.checkCitations(ctx, sess, in)
	if err != nil {
		return VerdictAck{}, err
	}
	review, err := sess.req.Gate.ParseVerdict(checked)
	if err != nil {
		if unplaced > 0 {
			err = fmt.Errorf("%w (%d findings were dropped because the path or line they cite is not in the checkout)", err, unplaced)
		}
		return VerdictAck{}, err
	}
	if err := s.uncheckedClaims(ctx, sess, id, review); err != nil {
		return VerdictAck{}, err
	}
	if err := sess.accept(review); err != nil {
		return VerdictAck{}, err
	}
	return VerdictAck{Verdict: string(review.Verdict()), Findings: len(review.Findings()), Dropped: review.Dropped()}, nil
}

func (s *Service) Brief(ctx context.Context, id domain.RunID) (Brief, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return Brief{}, err
	}
	req := sess.req
	view := task.ViewOfTask(req.Task)
	brief := Brief{
		Task: view.ID, Title: view.Title, Objective: view.Objective, Criteria: view.Criteria, Constraints: view.Constraints, Scope: view.Scope,
		Checklist: view.Checklist, Attempt: view.Attempts, Commit: req.Subject.Commit().String(), Categories: sess.categories,
	}
	if len(sess.places) == 1 {
		brief.Commit = sess.places[0].commit()
	}
	var changes []domain.FileChange
	for _, p := range sess.places {
		if len(sess.places) > 1 {
			brief.Roots = append(brief.Roots, BriefRoot{Root: p.Root.String(), Folder: sess.dirs[p.Root], Commit: p.commit()})
		}
		if !p.changed() {
			continue
		}
		got, err := s.changesOf(ctx, p, req.Task)
		if err != nil {
			return Brief{}, fmt.Errorf("review: read the changed files: %w", err)
		}
		for _, c := range got {
			c.Path = p.path(c.Path)
			changes = append(changes, c)
		}
	}
	for _, c := range changes[:min(len(changes), maxChangedFilesSeen)] {
		brief.Changed = append(brief.Changed, task.FileStat{Path: c.Path, Kind: c.Kind, Added: c.LinesAdded, Removed: c.LinesGone})
	}
	if req.Task.InGoal() {
		brief.Goal = req.Goal.Brief().String()
	}
	if req.Task.InGoal() && req.Task.Kind() != domain.KindResearch {
		brief.Siblings, brief.Overlaps = s.siblingsOf(ctx, sess, changes)
	}
	if detachedFor(req.Task) {
		brief.SpotCheck = spotCheckOf(sess.research.spot)
	}
	return brief, nil
}

func (s *Service) siblingsOf(ctx context.Context, sess *session, own []domain.FileChange) ([]Sibling, []Overlap) {
	req := sess.req
	if s.tasks == nil {
		return nil, nil
	}
	board, err := s.tasks.Board(ctx)
	if err != nil {
		s.settings.Logger.Warn("review: the other tasks of the goal could not be read", "error", err)
		return nil, nil
	}
	var siblings []Sibling
	byPath := map[string][]string{}
	for _, other := range board.Tasks {
		if other.GoalID() != req.Task.GoalID() || other.ID() == req.Task.ID() || other.State() == domain.TaskStateCancelled || other.Kind() == domain.KindResearch {
			continue
		}
		paths := s.pathsOf(ctx, sess.places, other)
		for _, p := range paths {
			byPath[p] = append(byPath[p], other.ID().String())
		}
		if len(siblings) < maxSiblings {
			siblings = append(siblings, Sibling{Task: other.ID().String(), Title: other.Contract().Title().String(), State: string(other.State()), Changed: paths[:min(len(paths), maxPathsPerSibling)]})
		}
	}
	var overlaps []Overlap
	for _, c := range own {
		if tasks := byPath[c.Path]; len(tasks) > 0 && len(overlaps) < maxOverlaps {
			overlaps = append(overlaps, Overlap{Path: c.Path, Tasks: tasks})
		}
	}
	return siblings, overlaps
}

func (s *Service) pathsOf(ctx context.Context, places []Place, other domain.Task) []string {
	var paths []string
	for _, p := range places {
		changes, err := s.changesOf(ctx, p, other)
		if err != nil {
			return nil
		}
		for _, c := range changes {
			paths = append(paths, p.path(c.Path))
		}
	}
	slices.Sort(paths)
	return paths
}

func (s *Service) headOf(ctx context.Context, p Place, other domain.Task) (domain.Subject, error) {
	if !other.Delivery().IsZero() || p.Folder != nil {
		return other.Delivery().Of(p.Root), nil
	}
	if other.Pin().IsZero() {
		return domain.Subject{}, fmt.Errorf("%w: the task %s has not started, it has no work yet", domain.ErrConflict, other.ID())
	}
	return s.git.Head(ctx, p.Repository.String(), other.Branch())
}

func (s *Service) changesOf(ctx context.Context, p Place, other domain.Task) ([]domain.FileChange, error) {
	if p.Folder != nil {
		return other.Delivery().ChangesOf(p.Root).FileChanges(), nil
	}
	head, err := s.headOf(ctx, p, other)
	if err != nil || head == (domain.Subject{}) {
		return nil, err
	}
	return s.git.Changes(ctx, p.Repository.String(), other.Pin().Base(p.Root), head)
}

func (s *Service) Diff(ctx context.Context, id domain.RunID, q DiffQuery) (DiffPage, error) {
	sess, err := s.liveSession(id)
	if err != nil {
		return DiffPage{}, err
	}
	target, err := s.diffTarget(ctx, sess, q.Task)
	if err != nil {
		return DiffPage{}, err
	}
	var text strings.Builder
	truncated := false
	for _, p := range sess.places {
		head, err := s.headOf(ctx, p, target)
		if err != nil {
			return DiffPage{}, err
		}
		if head == (domain.Subject{}) {
			continue
		}
		key := diffKey{target.ID(), p.Root, head.Commit()}
		diff, cached := sess.cachedDiff(key)
		if !cached {
			if diff, err = s.diffOf(ctx, p, target, head); err != nil {
				return DiffPage{}, fmt.Errorf("review: read the diff: %w", err)
			}
			sess.keepDiff(key, diff)
		}
		text.WriteString(task.DiffInRoot(diff.Text, p.Root))
		truncated = truncated || diff.Truncated
	}
	shown := text.String()
	if q.Path != "" {
		var found bool
		if shown, found = fileSection(shown, q.Path); !found {
			return DiffPage{}, fmt.Errorf("%w: path %q is not in the diff of this task", domain.ErrInvalid, q.Path)
		}
	}
	page, err := pageOf(shown, q.Offset, q.Limit)
	page.Task, page.Path, page.Truncated = target.ID().String(), q.Path, truncated
	return page, err
}

func (s *Service) diffOf(ctx context.Context, p Place, target domain.Task, head domain.Subject) (task.Diff, error) {
	if p.Folder != nil {
		return s.git.FolderDiff(ctx, p.Repository.String(), p.Folder.backupOf(target.ID()), target.Delivery().ChangesOf(p.Root))
	}
	return s.git.Diff(ctx, p.Repository.String(), target.Pin().Base(p.Root), head)
}

func (s *Service) diffTarget(ctx context.Context, sess *session, named string) (domain.Task, error) {
	own := sess.req.Task
	if named == "" || named == own.ID().String() {
		return own, nil
	}
	taskID, err := domain.ParseTaskID(named)
	if own.Kind() == domain.KindResearch {
		return domain.Task{}, fmt.Errorf("%w: a research review reads only its own report, not another task's diff", domain.ErrInvalid)
	}
	if err != nil || !own.InGoal() || !slices.Contains(sess.req.Goal.Tasks(), taskID) || s.tasks == nil {
		return domain.Task{}, fmt.Errorf("%w: task %q is not another task of this goal", domain.ErrInvalid, named)
	}
	board, err := s.tasks.Board(ctx)
	if err != nil {
		return domain.Task{}, err
	}
	i := slices.IndexFunc(board.Tasks, func(t domain.Task) bool { return t.ID() == taskID })
	if i < 0 {
		return domain.Task{}, fmt.Errorf("%w: task %s", domain.ErrNotFound, taskID)
	}
	return board.Tasks[i], nil
}
