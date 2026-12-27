package schedule

import (
	"context"
	"time"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/room"
	"github.com/bionis-labs/silly-cone-valley/usecases/roster"
	"github.com/bionis-labs/silly-cone-valley/usecases/run"
	"github.com/bionis-labs/silly-cone-valley/usecases/task"
	"github.com/bionis-labs/silly-cone-valley/usecases/work"
)

type Reader interface {
	Board(ctx context.Context) (task.Snapshot, error)
	Snapshot(ctx context.Context) (roster.Snapshot, error)
	task.HistoryReader
}

type Runs interface {
	Live() run.LiveView
	Lane() run.LaneView
	RuntimeRefusal() string
	Stopped(ctx context.Context) ([]domain.RunID, error)
}

type ReviewWaits interface {
	WaitingForReviewer() map[domain.TaskID]domain.Role
}

type Asks interface {
	Holds(ctx context.Context) (domain.AskHolds, error)
}

type Rooms interface {
	Find(ctx context.Context, f room.Filter) (room.Snapshot, error)
	Turning(id domain.RoomID) bool
}

type Starter interface {
	Start(ctx context.Context, in work.StartInput) (task.TaskView, error)
	Resume(ctx context.Context, taskID string) (task.TaskView, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}
