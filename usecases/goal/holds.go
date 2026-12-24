package goal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

const (
	holdWake  = 30 * time.Second
	holdRetry = 5 * time.Second
)

type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

func (s *Service) WithHoldClock(clock Clock) *Service {
	s.holdClock = clock
	return s
}

func (s *Service) autoApprovalRule(ctx context.Context, id domain.GoalID) (domain.AutoApprovalCase, bool) {
	g, err := s.store.GetGoal(ctx, id)
	if err != nil {
		s.settings.Logger.Warn("goal: the goal could not be read for auto-approval, its plan waits for the owner", "goal", id.String(), "error", err)
		return domain.AutoApprovalCase{}, false
	}
	project, err := s.store.GetProject(ctx, g.ProjectID())
	if err != nil {
		s.settings.Logger.Warn("goal: the project could not be read for auto-approval, the plan waits for the owner", "goal", id.String(), "error", err)
		return domain.AutoApprovalCase{}, false
	}
	board, err := s.store.Board(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: the earlier goals could not be read for auto-approval, the plan waits for the owner", "goal", id.String(), "error", err)
		return domain.AutoApprovalCase{}, false
	}
	floor, err := s.floor(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: the roster could not be read for auto-approval, the plan waits for the owner", "goal", id.String(), "error", err)
		return domain.AutoApprovalCase{}, false
	}
	approvedBefore := slices.ContainsFunc(board.Goals, func(other domain.Goal) bool {
		return other.ProjectID() == g.ProjectID() && other.ID() != id && len(other.Tasks()) > 0
	})
	return domain.AutoApprovalCase{Settings: project.AutoApproval(), FirstPlan: !approvedBefore, Floor: floor}, true
}

func proposeChecked(g domain.Goal, plan domain.Plan, rule domain.AutoApprovalCase, ruled bool, at, holdAt time.Time) (domain.Goal, []domain.Event, error) {
	rule.Plan, rule.Replan = plan.Input(), g.PlansAgain()
	proposed, events, err := g.Propose(plan, at)
	if err != nil || !ruled {
		return proposed, events, err
	}
	checked, held, err := proposed.CheckAutoApproval(domain.AutoApproval(rule), holdAt)
	return checked, append(events, held...), err
}

func (s *Service) StopHold(ctx context.Context, id string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	if _, waiting := g.Amendment(); g.State() != domain.GoalStateProposed && !waiting {
		return GoalView{}, fmt.Errorf("%w: the plan was already decided, so there is no automatic approval to stop", domain.ErrConflict)
	}
	stopped, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.StopHold(s.holdClock.Now())
	})
	if err != nil {
		return GoalView{}, err
	}
	s.freed()
	return s.view(ctx, stopped)
}

type SetAutoApprovalInput struct {
	ProjectID string
	Settings  domain.AutoApprovalSettingsInput
	KeepHold  bool
}

type ProjectSettings struct {
	Project    task.ProjectView
	EndedHolds int
}

func (s *Service) SetAutoApproval(ctx context.Context, in SetAutoApprovalInput) (ProjectSettings, error) {
	settings, err := domain.ParseAutoApprovalSettings(in.Settings)
	if err != nil {
		return ProjectSettings{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	changed, err := s.changeProject(ctx, in.ProjectID, func(p domain.Project) (domain.Project, []domain.Event) {
		if in.KeepHold {
			settings = settings.KeepingHoldOf(p.AutoApproval())
		}
		return p.SetAutoApproval(settings, s.env.Now())
	})
	if err != nil {
		return ProjectSettings{}, err
	}
	ended := 0
	if !settings.On() {
		if ended, err = s.endHoldsOf(ctx, changed.ID()); err != nil {
			return ProjectSettings{}, err
		}
	}
	view, err := s.projectView(ctx, changed)
	return ProjectSettings{Project: view, EndedHolds: ended}, err
}

func (s *Service) changeProject(ctx context.Context, projectID string, change func(domain.Project) (domain.Project, []domain.Event)) (domain.Project, error) {
	id, err := domain.ParseProjectID(projectID)
	if err != nil {
		return domain.Project{}, err
	}
	return s.store.UpdateProject(ctx, id, func(project domain.Project) (domain.Project, []domain.Event, error) {
		changed, events := change(project)
		return changed, events, nil
	})
}

func (s *Service) projectView(ctx context.Context, p domain.Project) (task.ProjectView, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return task.ProjectView{}, err
	}
	return task.ViewOfProject(p, board.Goals), nil
}

func (s *Service) endHoldsOf(ctx context.Context, project domain.ProjectID) (int, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return 0, err
	}
	ended := 0
	var errs []error
	for _, g := range board.Goals {
		if g.ProjectID() != project || !g.Held() {
			continue
		}
		_, err := s.store.UpdateGoal(ctx, g.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.StopHold(s.holdClock.Now()) })
		if err == nil {
			ended++
		}
		errs = append(errs, err)
	}
	if ended > 0 {
		s.freed()
	}
	return ended, errors.Join(errs...)
}

func (s *Service) StartHolds() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.holdsStarted {
		return
	}
	s.holdsStarted = true
	s.holdLoop.Go(s.watchHolds)
}

func (s *Service) nudgeHolds() {
	select {
	case s.holdsChanged <- struct{}{}:
	default:
	}
}

func (s *Service) watchHolds() {
	for {
		var wake <-chan time.Time
		next, err := s.fireDueHolds(s.ctx)
		switch {
		case err != nil:
			if s.ctx.Err() == nil {
				s.settings.Logger.Warn("goal: a held plan could not be approved, trying again", "error", err, "retry_in", holdRetry)
			}
			wake = s.holdClock.After(holdRetry)
		case !next.IsZero():
			wake = s.holdClock.After(min(next.Sub(s.holdClock.Now()), holdWake))
		}
		select {
		case <-wake:
		case <-s.holdsChanged:
		case <-s.ctx.Done():
			return
		}
	}
}

func (s *Service) fireDueHolds(ctx context.Context) (time.Time, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return time.Time{}, err
	}
	now := s.holdClock.Now()
	var next time.Time
	var errs []error
	for _, g := range board.Goals {
		if !g.Held() {
			continue
		}
		if next.IsZero() || g.HeldUntil().Before(next) {
			next = g.HeldUntil()
		}
		if now.Before(g.HeldUntil()) {
			continue
		}
		if _, waiting := g.Amendment(); waiting {
			errs = append(errs, s.fireAmendmentHold(ctx, g.ID()))
			continue
		}
		errs = append(errs, s.fireHold(ctx, g.ID()))
	}
	return next, errors.Join(errs...)
}

func (s *Service) fireHold(ctx context.Context, id domain.GoalID) error {
	approval, err := s.approveHeld(ctx, id)
	if err != nil || approval.At.IsZero() {
		return err
	}
	s.announce(ctx, approval)
	return nil
}

func (s *Service) approveHeld(ctx context.Context, id domain.GoalID) (Approval, error) {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	now := s.holdClock.Now()
	g, err := s.store.GetGoal(ctx, id)
	if err != nil || g.State() != domain.GoalStateProposed || !g.Held() || now.Before(g.HeldUntil()) {
		return Approval{}, err
	}
	project, err := s.store.GetProject(ctx, g.ProjectID())
	if err != nil {
		return Approval{}, err
	}
	if !project.AutoApproval().On() {
		return Approval{}, s.dropHold(ctx, id, now, "the project's auto-approval was turned off during the hold")
	}
	host, err := s.hostPersona(ctx)
	if err != nil {
		return Approval{}, err
	}
	ids, err := s.createTasks(ctx, g, nil)
	if errors.Is(err, domain.ErrInvalid) {
		return Approval{}, s.dropHold(ctx, id, now, err.Error())
	}
	if err != nil {
		return Approval{}, err
	}
	approved, err := s.store.UpdateGoal(ctx, id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.ApproveHeld(ids, host.Name(), now)
	})
	if err != nil {
		return Approval{}, err
	}
	return s.started(ctx, approved, now)
}

func (s *Service) started(ctx context.Context, approved domain.Goal, at time.Time) (Approval, error) {
	if err := s.sweepOrphans(ctx, approved); err != nil {
		s.settings.Logger.Warn("goal: tasks of an earlier plan could not be cancelled, they never start and the next sweep retries", "goal", approved.ID().String(), "error", err)
	}
	if s.kicker != nil {
		s.kicker.Kick()
	}
	view, err := s.view(ctx, approved)
	return Approval{Goal: view, At: at, By: approved.ApprovedBy(), Note: approved.ApprovalNote()}, err
}

func (s *Service) dropHold(ctx context.Context, id domain.GoalID, at time.Time, why string) error {
	s.settings.Logger.Warn("goal: a held plan was not approved automatically and waits for the owner", "goal", id.String(), "reason", why)
	_, err := s.store.UpdateGoal(ctx, id, func(g domain.Goal) (domain.Goal, []domain.Event, error) { return g.StopHold(at) })
	s.freed()
	return err
}

func (s *Service) freed() {
	if s.afterPlanning != nil {
		s.afterPlanning()
	}
}

func (s *Service) fireAmendmentHold(ctx context.Context, id domain.GoalID) error {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	g, err := s.store.GetGoal(ctx, id)
	if err != nil {
		return err
	}
	now := s.holdClock.Now()
	if _, waiting := g.Amendment(); !waiting || !g.Held() || now.Before(g.HeldUntil()) {
		return nil
	}
	release, err := s.holdShip(id)
	if err != nil {
		return err
	}
	defer release()
	return s.approveHeldAmendment(ctx, g, now)
}
