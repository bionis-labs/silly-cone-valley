package run

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

const restartTurn = "The engine restarted. Your last tool call may not have finished. Your last approval request was cancelled. Check what happened, then continue."

func (s *Service) Recover(ctx context.Context) error {
	snap, err := s.repo.LiveRuns(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range snap.Runs {
		switch r.State() {
		case domain.RunStateStarting, domain.RunStateLive, domain.RunStateResuming:
			errs = append(errs, s.recoverOne(ctx, r))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) recoverOne(ctx context.Context, r domain.Run) error {
	_, sweepErr := s.runtime.Sweep(ctx, r.Workspace().String(), r.Session().String())
	next, events, err := r.Interrupted(domain.InterruptEngineRestart, s.env.Now())
	if err != nil {
		return errors.Join(sweepErr, err)
	}
	return errors.Join(sweepErr, s.repo.SaveRun(ctx, next, events...))
}

func (s *Service) Stopped(ctx context.Context) ([]domain.RunID, error) {
	snap, err := s.repo.LiveRuns(ctx)
	if err != nil {
		return nil, err
	}
	var ids []domain.RunID
	for _, r := range snap.Runs {
		if r.State() == domain.RunStateHibernated || r.State() == domain.RunStateInterrupted {
			ids = append(ids, r.ID())
		}
	}
	return ids, nil
}

func (s *Service) Drain(ctx context.Context) error {
	s.mu.Lock()
	s.draining = true
	s.stopCompact()
	s.laneOnce.Do(func() { close(s.laneStop) })
	actors := make([]*actor, 0, len(s.runs))
	for _, a := range s.runs {
		actors = append(actors, a)
	}
	s.mu.Unlock()
	for _, a := range actors {
		a.requestDrain()
	}
	for _, a := range actors {
		select {
		case <-a.done:
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	return nil
}

func (a *actor) requestDrain() {
	a.mail.post(func(a *actor) bool { a.beginDrain(); return false })
}

func (a *actor) beginDrain() {
	if a.ending != notEnding {
		return
	}
	a.ending = endingDrain
	now := a.svc.env.Now()
	if a.run.State() == domain.RunStateLive {
		a.do(a.run.Drain(now))
	} else {
		a.do(a.run.Interrupted(domain.InterruptEngineRestart, now))
	}
	a.svc.wg.Go(func() {
		_, _ = a.session.Stop(context.WithoutCancel(a.svc.ctx), a.svc.settings.StopGrace)
		a.mail.post(func(*actor) bool { return true })
	})
}

func (s *Service) Resume(ctx context.Context, runID string) (RunView, error) {
	id, err := domain.ParseRunID(runID)
	if err != nil {
		return RunView{}, err
	}
	r, err := s.getRun(ctx, id)
	if err != nil {
		return RunView{}, err
	}
	if !s.claim(id) {
		return RunView{}, conflictOf(ErrRunBusy, "run %s is already live or starting", id)
	}
	a, view, err := s.resumeClaimed(ctx, r)
	s.unclaim(id)
	if err != nil {
		return RunView{}, err
	}
	kept := context.WithoutCancel(ctx)
	err = s.openingTurn(kept, a, endingResumeFailed, func(a *actor, reply chan<- error) bool { return a.sendRestartTurn(kept, reply) })
	if err != nil {
		return RunView{}, err
	}
	return view, nil
}

func (s *Service) resumeClaimed(ctx context.Context, stored domain.Run) (*actor, RunView, error) {
	resuming, _, err := stored.Resume()
	if err != nil {
		return nil, RunView{}, err
	}
	if _, err := s.onTheFloor(ctx, stored.PersonaID()); err != nil {
		return nil, RunView{}, err
	}
	startAt, err := s.slot(stored.PersonaID())
	if err != nil {
		return nil, RunView{}, err
	}
	a, view, err := s.resume(ctx, resuming, startAt)
	if err != nil {
		s.unreserve(stored.PersonaID())
	}
	return a, view, err
}

func (s *Service) resume(ctx context.Context, r domain.Run, startAt time.Time) (*actor, RunView, error) {
	defer s.wg.Done()
	if err := s.waitUntil(ctx, startAt); err != nil {
		return nil, RunView{}, err
	}
	persona, err := s.onTheFloor(ctx, r.PersonaID())
	if err != nil {
		return nil, RunView{}, err
	}
	if err := s.startsOn(persona, !r.Confined()); err != nil {
		return nil, RunView{}, err
	}
	if err := s.repo.SaveRun(ctx, r); err != nil {
		return nil, RunView{}, err
	}
	if _, err := s.runtime.Sweep(ctx, r.Workspace().String(), r.Session().String()); err != nil {
		s.settings.Logger.Warn("run: sweep before resume failed", "run", r.ID().String(), "error", err)
	}
	var task TaskRun
	if s.taskRuns != nil {
		var err error
		if task, err = s.contextOf(ctx, r); err != nil {
			return nil, RunView{}, s.resumeFailed(r, err)
		}
	}
	if task.Regular == r.Confined() {
		return nil, RunView{}, s.resumeFailed(r, fmt.Errorf("%w: the run started in another mode than it would resume in, start a new run instead", ErrPersonaChanged))
	}
	a := newActor(s, r)
	a.owner = task.Chat
	s.restoreSkills(ctx, a, r, persona)
	s.offerKnowledge(ctx, a, task.Regular, false)
	a.restoreWatch(s.ctx)
	spec := s.specFor(ctx, a, r, true, task, persona)
	a.checklist = s.checklistOf(ctx, a)
	session, err := s.runtime.Start(ctx, spec)
	if err != nil {
		s.lookAgainAtRuntime(err)
		s.releaseKnowledge(ctx, a)
		return nil, RunView{}, s.resumeFailed(r, err)
	}
	draining := s.register(a)
	view := viewOf(r)
	a.attach(session)
	if draining {
		a.requestDrain()
	}
	return a, view, nil
}

func (s *Service) onTheFloor(ctx context.Context, id domain.PersonaID) (domain.Persona, error) {
	persona, err := s.repo.Get(ctx, id)
	if err != nil {
		return domain.Persona{}, err
	}
	if persona.Dismissed() {
		return domain.Persona{}, notOnTheFloor(persona)
	}
	return persona, nil
}

func (s *Service) resumeFailed(r domain.Run, cause error) error {
	next, events, err := r.Interrupted(domain.InterruptResumeFailed, s.env.Now())
	if err == nil {
		err = s.repo.SaveRun(context.WithoutCancel(s.ctx), next, events...)
	}
	return errors.Join(cause, err)
}

func (s *Service) contextOf(ctx context.Context, r domain.Run) (TaskRun, error) {
	task, claimed, err := s.taskRuns.Context(ctx, r.ID())
	if err != nil || claimed {
		return task, err
	}
	return TaskRun{Tools: []string{}}, nil
}
