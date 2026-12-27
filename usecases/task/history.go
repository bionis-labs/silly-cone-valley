package task

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/feed"
)

type HistoryReader interface {
	TaskHistory(ctx context.Context, id domain.TaskID, after uint64, limit int) ([]feed.Entry, error)
}

func SpentAttempts(ctx context.Context, reader HistoryReader, t domain.Task) (int, error) {
	history, err := WholeHistory(ctx, reader, t.ID())
	if err != nil {
		return 0, err
	}
	return domain.SpentAttempts(t.Attempts(), history), nil
}

func WholeHistory(ctx context.Context, repo HistoryReader, id domain.TaskID) ([]domain.Event, error) {
	var events []domain.Event
	for after := uint64(0); ; {
		page, err := repo.TaskHistory(ctx, id, after, historyPage)
		if err != nil {
			return nil, err
		}
		for _, entry := range page {
			events = append(events, entry.Event)
			after = entry.Seq
		}
		if len(page) < historyPage {
			return events, nil
		}
	}
}

func (s *Service) Attempts(ctx context.Context, id string) ([]domain.TaskAttempt, error) {
	taskID, err := domain.ParseTaskID(id)
	if err != nil {
		return nil, err
	}
	events, err := WholeHistory(ctx, s.repo, taskID)
	if err != nil {
		return nil, err
	}
	return domain.TaskAttempts(events), nil
}

func (s *Service) viewWithSince(ctx context.Context, t domain.Task) (TaskView, error) {
	view := ViewOfTask(t)
	history, err := WholeHistory(ctx, s.repo, t.ID())
	if err != nil {
		return TaskView{}, err
	}
	view.StateSince, _ = domain.StateSince(history)
	var goal domain.Goal
	if t.InGoal() {
		if goal, err = s.repo.GetGoal(ctx, t.GoalID()); err != nil {
			return TaskView{}, err
		}
	}
	view.CommentsTo = s.commentsTo(t, goal)
	return view, nil
}
