package goal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type AmendmentOutcome struct {
	Goal     GoalView
	Decision string
	By       domain.Approver
	Reason   string
	Note     string
	Added    []string
	Dropped  []string
	Brief    bool
}

const (
	AmendmentApplied  = "applied"
	AmendmentRejected = "rejected"
)

func (s *Service) AfterAmendment(observe func(ctx context.Context, o AmendmentOutcome)) *Service {
	s.afterAmendment = observe
	return s
}

func (s *Service) announceAmendment(ctx context.Context, o AmendmentOutcome) {
	if s.afterAmendment == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.wg.Go(func() { s.afterAmendment(ctx, o) })
}

func (s *Service) taskStates(ctx context.Context, g domain.Goal) (map[domain.PlanKey]domain.TaskState, error) {
	tasks, err := s.loadTasks(ctx, g)
	if err != nil {
		return nil, err
	}
	states := make(map[domain.PlanKey]domain.TaskState, len(tasks))
	for _, planned := range g.PlannedTasks() {
		if t, found := tasks[planned.ID]; found {
			states[planned.Key] = t.State()
		}
	}
	return states, nil
}

func (s *Service) parseAmendment(ctx context.Context, g domain.Goal, in domain.AmendmentInput) (domain.Amendment, error) {
	if !g.Amendable() {
		return domain.Amendment{}, fmt.Errorf("%w: a %s goal cannot be amended", domain.ErrConflict, g.State())
	}
	states, err := s.taskStates(ctx, g)
	if err != nil {
		return domain.Amendment{}, err
	}
	return domain.ParseAmendment(g.Plan(), states, in)
}

func (s *Service) Amend(ctx context.Context, id string, in domain.AmendmentInput) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	release, err := s.holdShip(goalID)
	if err != nil {
		return GoalView{}, err
	}
	defer release()
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	a, err := s.parseAmendment(ctx, g, in)
	if err != nil {
		return GoalView{}, err
	}
	return s.apply(ctx, g, a, domain.ApprovedByOwner, func(g domain.Goal, ids []domain.TaskID, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.Amend(a, ids, at)
	})
}

func (s *Service) ApproveAmendment(ctx context.Context, id string) (GoalView, error) {
	goalID, err := domain.ParseGoalID(id)
	if err != nil {
		return GoalView{}, err
	}
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	release, err := s.holdShip(goalID)
	if err != nil {
		return GoalView{}, err
	}
	defer release()
	g, err := s.store.GetGoal(ctx, goalID)
	if err != nil {
		return GoalView{}, err
	}
	a, waiting := g.Amendment()
	if !waiting {
		return GoalView{}, fmt.Errorf("%w: this goal has no amendment waiting to be decided", domain.ErrConflict)
	}
	if err := s.checkAmendment(ctx, g); err != nil {
		return GoalView{}, err
	}
	return s.apply(ctx, g, a, domain.ApprovedByOwner, func(g domain.Goal, ids []domain.TaskID, at time.Time) (domain.Goal, []domain.Event, error) {
		return g.ApproveAmendment(ids, at)
	})
}

func (s *Service) checkAmendment(ctx context.Context, g domain.Goal) error {
	states, err := s.taskStates(ctx, g)
	if err != nil {
		return err
	}
	return g.CheckAmendment(states)
}

func (s *Service) RejectAmendment(ctx context.Context, id, note string) (GoalView, error) {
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
	a, waiting := g.Amendment()
	if !waiting {
		return GoalView{}, fmt.Errorf("%w: this goal has no amendment waiting to be decided", domain.ErrConflict)
	}
	rejected, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.RejectAmendment(note, s.env.Now())
	})
	if err != nil {
		return GoalView{}, err
	}
	s.freed()
	view, err := s.view(ctx, rejected)
	s.announceAmendment(ctx, outcomeOf(view, a, AmendmentRejected, domain.ApprovedByOwner, note))
	s.readiness(ctx, goalID)
	return view, err
}

func (s *Service) ProposeAmendment(ctx context.Context, id string, in domain.AmendmentInput) (GoalView, error) {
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
	a, err := s.parseAmendment(ctx, g, in)
	if err != nil {
		return GoalView{}, err
	}
	verdict := s.amendmentVerdict(ctx, g, a)
	proposed, err := s.store.UpdateGoal(ctx, goalID, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.ProposeAmendment(a, verdict, s.holdClock.Now())
	})
	if err != nil {
		return GoalView{}, err
	}
	if proposed.Held() {
		s.nudgeHolds()
	}
	return s.view(ctx, proposed)
}

func (s *Service) amendmentVerdict(ctx context.Context, g domain.Goal, a domain.Amendment) domain.AutoApprovalVerdict {
	project, err := s.store.GetProject(ctx, g.ProjectID())
	if err != nil {
		s.settings.Logger.Warn("goal: the project could not be read for auto-approval, the amendment waits for the owner", "goal", g.ID().String(), "error", err)
		return domain.AutoApprovalVerdict{}
	}
	floor, err := s.floor(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: the roster could not be read for auto-approval, the amendment waits for the owner", "goal", g.ID().String(), "error", err)
		return domain.AutoApprovalVerdict{}
	}
	return domain.AmendmentApproval(a.Added(), project.AutoApproval(), floor)
}

func (s *Service) holdShip(id domain.GoalID) (func(), error) {
	if s.ships == nil {
		return func() {}, nil
	}
	release, ok := s.ships.HoldShip(id)
	if !ok {
		return nil, &domain.ConflictError{Reason: "this goal is being pushed right now, wait for the push to finish and change it after"}
	}
	return release, nil
}

type amendMove func(g domain.Goal, ids []domain.TaskID, at time.Time) (domain.Goal, []domain.Event, error)

func (s *Service) apply(ctx context.Context, g domain.Goal, a domain.Amendment, by domain.Approver, move amendMove) (GoalView, error) {
	ids, err := s.createAmendedTasks(ctx, g, a)
	if err != nil {
		return GoalView{}, err
	}
	dropped := s.droppedTasks(g, a)
	amended, err := s.store.UpdateGoal(ctx, g.ID(), func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return move(g, ids, s.env.Now())
	})
	if err != nil {
		return GoalView{}, err
	}
	return s.afterApplied(ctx, amended, a, dropped, by)
}

func (s *Service) afterApplied(ctx context.Context, amended domain.Goal, a domain.Amendment, dropped []domain.TaskID, by domain.Approver) (GoalView, error) {
	cancelErr := s.cancelAll(ctx, dropped)
	if s.kicker != nil {
		s.kicker.Kick()
	}
	s.freed()
	s.readiness(ctx, amended.ID())
	view, err := s.view(ctx, amended)
	if err != nil {
		return GoalView{}, err
	}
	s.announceAmendment(ctx, outcomeOf(view, a, AmendmentApplied, by, ""))
	if cancelErr != nil {
		return view, fmt.Errorf("goal: the amendment was recorded but a dropped task could not be cancelled, amend again or cancel it by hand: %w", cancelErr)
	}
	return view, nil
}

func (s *Service) readiness(ctx context.Context, id domain.GoalID) {
	if s.afterReadiness == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	ctx = context.WithoutCancel(ctx)
	s.wg.Go(func() {
		s.untilReleased()
		s.afterReadiness(ctx, id)
	})
}

func (s *Service) untilReleased() {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
}

func (s *Service) AfterReadiness(check func(ctx context.Context, id domain.GoalID)) *Service {
	s.afterReadiness = check
	return s
}

func (s *Service) droppedTasks(g domain.Goal, a domain.Amendment) []domain.TaskID {
	var ids []domain.TaskID
	for _, key := range a.Dropped() {
		if id, found := g.TaskOf(key); found {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *Service) createAmendedTasks(ctx context.Context, g domain.Goal, a domain.Amendment) ([]domain.TaskID, error) {
	added := a.Added()
	for _, item := range added {
		if !item.RoleFitsKind() {
			return nil, fmt.Errorf("%w: the %s task %q is given to the %s role", domain.ErrInvalid, item.Kind(), item.Key(), item.Role())
		}
	}
	idOf := make(map[domain.PlanKey]domain.TaskID, len(g.Tasks())+len(added))
	for _, planned := range g.PlannedTasks() {
		idOf[planned.Key] = planned.ID
	}
	ids := make([]domain.TaskID, len(added))
	for i, item := range added {
		id, err := s.unusedTaskID(ctx, g, item.Key())
		if err != nil {
			return nil, err
		}
		ids[i], idOf[item.Key()] = id, id
	}
	for _, item := range inDependencyOrder(added) {
		if err := s.createTask(ctx, g, item, item.Review(), idOf); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (s *Service) unusedTaskID(ctx context.Context, g domain.Goal, key domain.PlanKey) (domain.TaskID, error) {
	id := taskIDFor(g.ID(), g.Plan(), key)
	for n := 2; ; n++ {
		left, err := s.store.GetTask(ctx, id)
		switch {
		case errors.Is(err, domain.ErrNotFound):
			return id, nil
		case err != nil:
			return "", err
		case left.State() != domain.TaskStateCancelled:
			return id, nil
		}
		id = taskIDFor(g.ID(), g.Plan(), key+domain.PlanKey("\x00"+strconv.Itoa(n)))
	}
}

func inDependencyOrder(items []domain.PlanItem) []domain.PlanItem {
	placed := make(map[domain.PlanKey]bool, len(items))
	ordered := make([]domain.PlanItem, 0, len(items))
	for len(ordered) < len(items) {
		progressed := false
		for _, item := range items {
			if placed[item.Key()] {
				continue
			}
			ready := !slices.ContainsFunc(item.DependsOn(), func(dep domain.PlanKey) bool {
				return !placed[dep] && slices.ContainsFunc(items, func(other domain.PlanItem) bool { return other.Key() == dep })
			})
			if ready {
				placed[item.Key()] = true
				ordered = append(ordered, item)
				progressed = true
			}
		}
		if !progressed {
			break
		}
	}
	return ordered
}

func outcomeOf(view GoalView, a domain.Amendment, decision string, by domain.Approver, note string) AmendmentOutcome {
	titles := make(map[string]string, len(view.Plan.Items))
	for _, item := range view.Plan.Items {
		titles[item.Key] = item.Title
	}
	o := AmendmentOutcome{Goal: view, Decision: decision, By: by, Reason: a.Reason(), Note: note}
	for _, item := range a.Added() {
		o.Added = append(o.Added, item.Contract().Title().String())
	}
	for _, key := range a.Dropped() {
		o.Dropped = append(o.Dropped, cmpTitle(titles[key.String()], key.String()))
	}
	_, o.Brief = a.Brief()
	return o
}

func cmpTitle(title, key string) string {
	if strings.TrimSpace(title) == "" {
		return key
	}
	return title
}

func (s *Service) approveHeldAmendment(ctx context.Context, g domain.Goal, now time.Time) error {
	a, _ := g.Amendment()
	project, err := s.store.GetProject(ctx, g.ProjectID())
	if err != nil {
		return err
	}
	if !project.AutoApproval().On() {
		return s.dropHold(ctx, g.ID(), now, "the project's auto-approval was turned off during the hold")
	}
	host, err := s.hostPersona(ctx)
	if err != nil {
		return err
	}
	if err = s.checkAmendment(ctx, g); err == nil {
		_, err = s.apply(ctx, g, a, domain.ApprovedByEngine, func(g domain.Goal, ids []domain.TaskID, _ time.Time) (domain.Goal, []domain.Event, error) {
			return g.ApproveHeldAmendment(ids, host.Name(), now)
		})
	}
	if errors.Is(err, domain.ErrInvalid) {
		return s.dropHold(ctx, g.ID(), now, err.Error())
	}
	return err
}

func (s *Service) sweepDropped(ctx context.Context, g domain.Goal) error {
	var errs []error
	var after uint64
	for {
		page, err := s.store.GoalHistory(ctx, g.ID(), after, approvalPage)
		if err != nil {
			return err
		}
		for _, entry := range page {
			after = entry.Seq
			amended, ok := entry.Event.(domain.GoalAmended)
			if !ok {
				continue
			}
			for _, key := range amended.Amendment.Drop {
				if id, found := g.TaskOf(domain.PlanKey(key)); found {
					errs = append(errs, s.cancelTask(ctx, id))
				}
			}
		}
		if len(page) < approvalPage {
			return errors.Join(errs...)
		}
	}
}
