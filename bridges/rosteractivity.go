package bridges

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/goal"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
)

type workReader interface {
	Board(ctx context.Context) (task.Snapshot, error)
	Rooms(ctx context.Context, filter room.Filter) (room.Snapshot, error)
}

type rosterActivity struct {
	runs  *run.Service
	goals *goal.Service
	work  workReader
}

func (a rosterActivity) WhileIdle(ctx context.Context, ids []domain.PersonaID, do func() error) (bool, error) {
	for _, id := range ids {
		if idle := idleChatOf(ctx, a.runs, id); idle != "" {
			if err := a.runs.Stop(ctx, idle); err != nil {
				return false, err
			}
		}
	}
	return a.reserve(ids, do)
}

func (a rosterActivity) reserve(ids []domain.PersonaID, do func() error) (bool, error) {
	if len(ids) == 0 {
		return true, do()
	}
	inner := false
	held, err := a.runs.WhileIdle(ids[0], func() error {
		var err error
		inner, err = a.reserve(ids[1:], do)
		return err
	})
	return held && inner, err
}

func (a rosterActivity) Working(ctx context.Context, id domain.PersonaID) (bool, error) {
	live, held, err := a.runs.LiveOf(ctx, id)
	return held && !isIdleChat(live), err
}

func (a rosterActivity) WhileNotPlanning(ctx context.Context, do func() error) (bool, error) {
	return a.goals.WhileNotPlanning(ctx, do)
}

func (a rosterActivity) EngagementOf(ctx context.Context, id domain.PersonaID) (domain.Engagement, error) {
	board, err := a.work.Board(ctx)
	if err != nil {
		return domain.EngagementNone, err
	}
	rooms, err := a.work.Rooms(ctx, room.Filter{})
	if err != nil {
		return domain.EngagementNone, err
	}
	stopped, err := a.runs.Stopped(ctx)
	if err != nil {
		return domain.EngagementNone, err
	}
	return domain.EngagementOf(board.Tasks, rooms.Rooms, stopped, id), nil
}
