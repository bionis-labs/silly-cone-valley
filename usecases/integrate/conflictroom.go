package integrate

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

func (s *Service) askForRoom(ctx context.Context, a attempt, conflicts []string, conflicted MergeResult) error {
	if s.rooms == nil || len(conflicts) == 0 {
		return nil
	}
	history, err := task.WholeHistory(ctx, s.repo, a.task.ID())
	if err != nil {
		return err
	}
	if !domain.ConflictStreak(history, conflicts) {
		return nil
	}
	other, found := s.otherParty(ctx, a, conflicts, conflicted.ForkPoint)
	if !found {
		return nil
	}
	return s.rooms.MergeConflict(ctx, a.task, other, a.roomRoot(), a.prev.Commit(), conflicts, conflicted.Report)
}

func (s *Service) otherParty(ctx context.Context, a attempt, conflicts []string, forkPoint domain.GitHash) (domain.Task, bool) {
	if forkPoint == (domain.GitHash{}) {
		return domain.Task{}, false
	}
	merged, err := s.git.MergedTasks(ctx, a.dir, forkPoint, a.prev.Commit(), conflicts)
	if err != nil {
		s.log.WarnContext(ctx, "integrate: the tasks that merged the conflicting files could not be found, so no war room opens", "task", a.task.ID().String(), "error", err)
		return domain.Task{}, false
	}
	var best MergedTask
	for _, m := range merged {
		if m.ID != a.task.ID() && len(m.Paths) > len(best.Paths) {
			best = m
		}
	}
	if best.ID == "" {
		return domain.Task{}, false
	}
	other, err := s.repo.GetTask(ctx, best.ID)
	if errors.Is(err, domain.ErrNotFound) || err == nil && other.Persona() == a.task.Persona() {
		return domain.Task{}, false
	}
	if err != nil {
		s.log.WarnContext(ctx, "integrate: the task that merged the conflicting files could not be read, so no war room opens", "task", best.ID.String(), "error", err)
		return domain.Task{}, false
	}
	return other, true
}
