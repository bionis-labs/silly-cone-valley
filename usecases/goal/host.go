package goal

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
)

const (
	maxProblemRunes = 1000
	settleTries     = 5
)

func (s *Service) queue(id domain.GoalID) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	previous := s.hosts[id]
	ctx, cancel := context.WithCancelCause(s.ctx)
	mine := &hosting{cancel: cancel, done: make(chan struct{})}
	s.hosts[id] = mine
	s.wg.Go(func() {
		defer func() {
			close(mine.done)
			cancel(nil)
			s.mu.Lock()
			if s.hosts[id] == mine {
				delete(s.hosts, id)
			}
			s.mu.Unlock()
			s.freed()
		}()
		if previous != nil {
			select {
			case <-previous.done:
			case <-ctx.Done():
				return
			}
		}
		if !s.hostGoal(ctx, id) {
			s.settlePlanning(ctx, id)
		}
	})
	s.mu.Unlock()
}

func (s *Service) planning(id domain.GoalID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, busy := s.hosts[id]
	return busy
}

func (s *Service) stopPlanning(id domain.GoalID) {
	s.mu.Lock()
	h := s.hosts[id]
	s.mu.Unlock()
	if h != nil {
		h.cancel(ErrGoalCancelled)
	}
}

func (s *Service) hostGoal(ctx context.Context, id domain.GoalID) (settled bool) {
	for {
		if !s.awaitAnswer(ctx, id) {
			return false
		}
		g, err := s.store.GetGoal(ctx, id)
		if err != nil || g.State() != domain.GoalStatePlanning {
			if err != nil && ctx.Err() == nil {
				s.settings.Logger.Warn("goal: the goal to plan could not be read", "goal", id.String(), "error", err)
			}
			return false
		}
		problem, waited := s.planOnce(ctx, g)
		if problem == "" {
			return true
		}
		if !waited {
			s.recordFailure(ctx, id, problem)
			return false
		}
	}
}

func (s *Service) waitedIn(ctx context.Context, id domain.GoalID, run domain.RunID) bool {
	if s.asks == nil {
		return false
	}
	waited, err := s.asks.WaitedIn(ctx, run)
	if err != nil {
		s.settings.Logger.Warn("goal: whether the host waited for an answer could not be read, planning waits", "goal", id.String(), "error", err)
		return true
	}
	return waited
}

func (s *Service) asked(ctx context.Context, id domain.GoalID) bool {
	if s.asks == nil {
		return false
	}
	holds, err := s.asks.Holds(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: the open questions could not be read, planning waits", "goal", id.String(), "error", err)
		return true
	}
	return holds.Planning(id)
}

func (s *Service) awaitAnswer(ctx context.Context, id domain.GoalID) bool {
	defer s.setPlanWait(id, "")
	for {
		woken := s.waiter()
		if !s.asked(ctx, id) {
			return true
		}
		s.setPlanWait(id, PlanWaitAnswer)
		select {
		case <-woken:
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return false
		}
	}
}

func (s *Service) recordFailure(ctx context.Context, id domain.GoalID, problem string) bool {
	for range settleTries {
		_, err := s.store.UpdateGoal(context.WithoutCancel(ctx), id, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
			return g.PlanFailed(domain.ClipRunes(problem, maxProblemRunes), s.env.Now())
		})
		if err == nil || errors.Is(err, domain.ErrConflict) {
			return true
		}
		s.settings.Logger.Warn("goal: the planning failure could not be recorded", "goal", id.String(), "error", err)
		select {
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return false
		}
	}
	return false
}

func (s *Service) settlePlanning(ctx context.Context, id domain.GoalID) {
	for range settleTries {
		if s.ctx.Err() != nil || ctx.Err() != nil {
			return
		}
		g, err := s.store.GetGoal(context.WithoutCancel(ctx), id)
		if err == nil && !g.HostPlans() {
			return
		}
		if err == nil {
			s.recordFailure(ctx, id, "the host stopped without proposing a plan, so the goal could not be planned")
			return
		}
		select {
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return
		}
	}
	s.settings.Logger.Error("goal: a goal is planning with no host and the failure could not be recorded, the owner cannot retry it until the engine restarts", "goal", id.String())
}

func (s *Service) planOnce(ctx context.Context, g domain.Goal) (problem string, waited bool) {
	project, err := s.store.GetProject(ctx, g.ProjectID())
	if err != nil {
		return "the project of this goal could not be read: " + err.Error(), false
	}
	summary, err := s.repos.Summary(ctx, project, g.RootBase())
	if err != nil {
		s.settings.Logger.Warn("goal: the repository summary could not be written, planning without it", "goal", g.ID().String(), "error", err)
	}
	team, err := s.store.Snapshot(ctx)
	if err != nil {
		s.settings.Logger.Warn("goal: the roster could not be read, planning without it", "goal", g.ID().String(), "error", err)
	}
	sess := newSession(g.ID())
	req := StartRun{Prompt: BuildHostPrompt(g, project.Name().String(), project.Roots(), summary, team.Personas, domain.Hirable(team.Personas, team.Dismissed), s.loadOf(ctx), s.pastOf(ctx, g)...), Repository: project.Home().Repository(), Base: g.RootBase(), InPlace: project.Home().IsFolder()}
	runID, err := s.start(ctx, sess, req)
	if err != nil {
		return s.abort(err), false
	}
	defer s.finish(runID)
	select {
	case <-sess.decided:
	case <-sess.ended:
	case <-ctx.Done():
	}
	result := sess.seal()
	switch {
	case result.accepted:
		return "", false
	case ctx.Err() != nil:
		return s.abort(context.Cause(ctx)), false
	}
	return result.problem(), result.breaker == "" && (result.authLost || s.waitedIn(ctx, g.ID(), runID))
}

func (s *Service) abort(cause error) string {
	switch {
	case errors.Is(cause, ErrGoalCancelled), s.ctx.Err() != nil:
		return ""
	case errors.Is(cause, ErrNoHost):
		return "no persona has the role host, so nobody can plan this goal"
	}
	return "the host could not run: " + domain.OneLine(cause.Error())
}

func (s *Service) finish(id domain.RunID) {
	ctx, cancel := context.WithTimeout(context.Background(), stopGrace)
	defer cancel()
	if err := s.runs.Stop(ctx, id); err != nil {
		s.settings.Logger.Warn("goal: the host's run could not be stopped", "run", id.String(), "error", err)
	}
	s.runs.Close(id)
	s.mu.Lock()
	delete(s.live, id)
	s.mu.Unlock()
}

func (s *Service) start(ctx context.Context, sess *session, req StartRun) (domain.RunID, error) {
	var last error
	defer s.setPlanWait(sess.goal, "")
	for {
		persona, err := s.host(ctx)
		if err != nil {
			return "", err
		}
		woken := s.waiter()
		id, err := s.tryStart(ctx, sess, persona, req)
		if err == nil {
			return id, nil
		}
		if !retryable(err) {
			return "", err
		}
		last = err
		s.setPlanWait(sess.goal, planWaitOf(err))
		select {
		case <-woken:
		case <-s.env.After(s.settings.PollEvery):
		case <-ctx.Done():
			return "", fmt.Errorf("%w: no slot was free for the host, last reason: %v", context.Cause(ctx), cmp.Or(last, errors.New("none")))
		}
	}
}

func planWaitOf(err error) string {
	switch {
	case errors.Is(err, run.ErrRuntimeUnusable):
		return PlanWaitRuntime
	case errors.Is(err, run.ErrLanePaused):
		return PlanWaitPaused
	case errors.Is(err, run.ErrPersonaBusy):
		return PlanWaitPersona
	}
	return PlanWaitSlots
}

func (s *Service) setPlanWait(id domain.GoalID, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.hosts[id]; h != nil {
		h.waiting = kind
	}
}

func (s *Service) planWait(id domain.GoalID) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.hosts[id]; h != nil {
		return h.waiting
	}
	return ""
}

func retryable(err error) bool {
	return errors.Is(err, run.ErrRunBusy) || errors.Is(err, run.ErrLanePaused)
}

func (s *Service) tryStart(ctx context.Context, sess *session, persona domain.PersonaID, req StartRun) (domain.RunID, error) {
	if err := s.runs.CanStart(ctx, persona); err != nil {
		return "", err
	}
	id, err := domain.ParseRunID(s.env.NewID())
	if err != nil {
		return "", err
	}
	sess.inPlace = req.InPlace
	s.mu.Lock()
	s.live[id] = sess
	s.mu.Unlock()
	req.RunID, req.Persona, req.Agent = id, persona, s
	if err := s.runs.Start(ctx, req); err != nil {
		s.mu.Lock()
		delete(s.live, id)
		s.mu.Unlock()
		s.runs.Close(id)
		return "", err
	}
	return id, nil
}

func (s *Service) host(ctx context.Context) (domain.PersonaID, error) {
	p, err := s.hostPersona(ctx)
	return p.ID(), err
}

func (s *Service) floor(ctx context.Context) ([]domain.Persona, error) {
	snap, err := s.store.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("goal: read the roster: %w", err)
	}
	return snap.Personas, nil
}

func (s *Service) hostPersona(ctx context.Context) (domain.Persona, error) {
	snap, err := s.store.Snapshot(ctx)
	if err != nil {
		return domain.Persona{}, fmt.Errorf("goal: read the roster: %w", err)
	}
	for _, p := range snap.Personas {
		if p.Role() == domain.RoleHost {
			return p, nil
		}
	}
	return domain.Persona{}, ErrNoHost
}

func (s *Service) Propose(ctx context.Context, id domain.RunID, in domain.PlanInput) (PlanAck, error) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return PlanAck{}, fmt.Errorf("%w: run %s is not planning a goal", domain.ErrNotFound, id)
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if err := sess.refuseMore(); err != nil {
		return PlanAck{}, err
	}
	plan, err := domain.ParsePlan(in)
	if err != nil {
		return PlanAck{}, sess.reject(err)
	}
	ctx = context.WithoutCancel(ctx)
	s.lifecycle.Lock()
	rule, ruled := s.autoApprovalRule(ctx, sess.goal)
	proposed, err := s.store.UpdateGoal(ctx, sess.goal, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return proposeChecked(g, plan, rule, ruled, s.env.Now(), s.holdClock.Now())
	})
	s.lifecycle.Unlock()
	if err != nil {
		return PlanAck{}, err
	}
	if proposed.Held() {
		s.nudgeHolds()
	}
	sess.accept()
	return PlanAck{Tasks: len(plan.Items())}, nil
}

func (s *Service) Reply(ctx context.Context, id domain.RunID, answer string) error {
	sess, ok := s.sessionOf(id)
	if !ok {
		return fmt.Errorf("%w: run %s is not planning a goal", domain.ErrNotFound, id)
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if err := sess.refuseMore(); err != nil {
		return err
	}
	s.lifecycle.Lock()
	_, err := s.store.UpdateGoal(context.WithoutCancel(ctx), sess.goal, func(g domain.Goal) (domain.Goal, []domain.Event, error) {
		return g.Reply(answer, s.env.Now())
	})
	s.lifecycle.Unlock()
	if errors.Is(err, domain.ErrInvalid) || errors.Is(err, domain.ErrConflict) {
		return sess.reject(err)
	}
	if err != nil {
		return err
	}
	sess.accept()
	return nil
}

func (s *Service) RunEnded(id domain.RunID, outcome domain.Outcome) {
	if sess, ok := s.sessionOf(id); ok {
		switch outcome {
		case domain.OutcomeStartFailed:
			sess.markProcessStopped()
		case domain.OutcomeAuthFailed:
			sess.markAuthLost()
		}
		sess.markEnded()
	}
	s.wake()
}

func (s *Service) RunBreakerTripped(id domain.RunID, trip domain.BreakerTrip) {
	if sess, ok := s.sessionOf(id); ok && trip.Action != domain.BreakerSteer {
		sess.markBreaker(trip.StopReason())
	}
}

func (s *Service) RunInterrupted(id domain.RunID, _ domain.InterruptReason) {
	if sess, ok := s.sessionOf(id); ok {
		sess.markProcessStopped()
	}
	s.wake()
}

func (s *Service) TurnCompleted(id domain.RunID) {
	if sess, ok := s.sessionOf(id); ok {
		sess.markEnded()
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

func (s *Service) GoalOfRun(id domain.RunID) (domain.GoalID, bool) {
	sess, ok := s.sessionOf(id)
	if !ok {
		return "", false
	}
	return sess.goal, true
}

func (s *Service) Context(ctx context.Context, id domain.RunID) (run.TaskRun, bool, error) {
	if sess, ok := s.sessionOf(id); ok {
		reopened, err := s.runs.Reopen(ctx, id, s, sess.inPlace)
		return reopened, err == nil, err
	}
	host, err := s.runs.IsHost(ctx, id)
	if err != nil || !host {
		return run.TaskRun{}, false, err
	}
	return run.TaskRun{}, true, ErrPlanningOver
}
