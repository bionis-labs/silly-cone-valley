package room

import (
	"context"
	"errors"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

var unfinished = []domain.RoomState{domain.RoomStateOpen, domain.RoomStateDeciding, domain.RoomStateEscalated}

const followRetry = 5 * time.Second

func (s *Service) reconcile(ctx context.Context, f Filter) (asOf uint64, err error) {
	f.States = unfinished
	found, err := s.repo.Rooms(ctx, f)
	if err != nil {
		return 0, err
	}
	var failures []error
	for _, r := range found.Rooms {
		failures = append(failures, s.reconcileRoom(ctx, r))
	}
	return found.AsOf, errors.Join(failures...)
}

func (s *Service) reconcileRoom(ctx context.Context, r domain.Room) error {
	reason, err := s.endOf(ctx, r.Trigger())
	if err != nil || reason == "" {
		return err
	}
	_, err = s.repo.UpdateRoom(ctx, r.ID(), func(current domain.Room) (domain.Room, []domain.Event, error) {
		return current.Close(domain.RoomByEngine, reason, s.env.Now())
	})
	if errors.Is(err, domain.ErrConflict) {
		return nil
	}
	if err != nil {
		return err
	}
	s.stop(ctx, r.ID())
	s.changed()
	return nil
}

func (s *Service) endOf(ctx context.Context, t domain.RoomTrigger) (string, error) {
	if t.Kind == domain.RoomTriggerOwner || s.board == nil {
		return "", nil
	}
	goal, err := s.board.GetGoal(ctx, t.GoalID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "the goal is gone", nil
	case err != nil:
		return "", err
	case goal.State() == domain.GoalStateCancelled:
		return "the goal was cancelled", nil
	}
	task, err := s.board.GetTask(ctx, t.TaskID)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return "the task is gone", nil
	case err != nil:
		return "", err
	}
	switch {
	case task.State() == domain.TaskStateCancelled:
		return "the task was cancelled", nil
	case task.State() == domain.TaskStateDeferred:
		return "you deferred the task", nil
	case task.State() == domain.TaskStateFrozen:
		return "the task was frozen", nil
	case task.State() == domain.TaskStateDone:
		return "the task was merged", nil
	case task.Attempts() > t.Attempt:
		return "you started the task by hand", nil
	}
	return "", nil
}

func (s *Service) follow(after uint64, behind bool) {
	if s.events == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	root := s.root
	s.loopsEnd.Go(func() {
		for root.Err() == nil {
			if behind {
				select {
				case <-s.env.After(followRetry):
				case <-root.Done():
					return
				}
				next, err := s.reconcile(root, Filter{})
				if err != nil {
					continue
				}
				after, behind = max(after, next), false
			}
			err := s.events.Stream(root, after, func(e feed.Entry) error {
				if err := s.onEntry(root, e); err != nil {
					return err
				}
				after = e.Seq
				return nil
			})
			if root.Err() != nil {
				return
			}
			s.settings.Logger.Warn("room: the event log could not be followed, starting again", "error", err)
			behind = true
		}
	})
}

func (s *Service) onEntry(ctx context.Context, e feed.Entry) error {
	var err error
	switch ev := e.Event.(type) {
	case domain.TaskCancelled, domain.TaskDeferred, domain.TaskFrozen, domain.TaskStarted, domain.TaskMerged, domain.TaskPublished:
		if id, ok := domain.TaskOf(ev); ok {
			_, err = s.reconcile(ctx, Filter{Task: id})
		}
	case domain.GoalCancelled:
		if id, ok := domain.GoalOf(ev); ok {
			_, err = s.reconcile(ctx, Filter{Goal: id})
		}
	default:
		if _, isRoom := domain.RoomOf(ev); isRoom {
			s.changed()
		}
	}
	return err
}
