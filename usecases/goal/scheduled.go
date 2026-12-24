package goal

import (
	"context"
	"errors"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type origin struct {
	id       domain.GoalID
	schedule domain.ScheduleID
	logs     domain.CheckLogs
}

func (s origin) goalID(newID func() string) (domain.GoalID, error) {
	if s.id != "" {
		return s.id, nil
	}
	return domain.ParseGoalID(newID())
}

func (s *Service) HasProject(ctx context.Context, id domain.ProjectID) (bool, error) {
	_, err := s.store.GetProject(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) UnfinishedScheduled(ctx context.Context, schedule domain.ScheduleID, except domain.GoalID) (int, error) {
	board, err := s.store.Board(ctx)
	if err != nil {
		return 0, err
	}
	unfinished := 0
	for _, g := range board.Goals {
		if g.Schedule() == schedule && g.ID() != except && !g.State().Terminal() {
			unfinished++
		}
	}
	return unfinished, nil
}

func (s *Service) SubmitScheduled(ctx context.Context, id domain.GoalID, projectID domain.ProjectID, brief, data string, schedule domain.ScheduleID) error {
	if _, err := s.store.GetGoal(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	parsed, err := domain.ParseBrief(brief)
	if err != nil {
		return err
	}
	project, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return err
	}
	_, err = s.submitIn(ctx, project, parsed, domain.PullTarget{}, domain.GitHash{}, origin{id: id, schedule: schedule, logs: domain.CheckLogs(data)})
	return err
}
