package schedules

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Snapshot struct {
	AsOf      uint64
	Schedules []domain.Schedule
}

type Repository interface {
	Schedules(ctx context.Context) (Snapshot, error)
	GetSchedule(ctx context.Context, id domain.ScheduleID) (domain.Schedule, error)
	SaveSchedule(ctx context.Context, s domain.Schedule, events ...domain.Event) error
	UpdateSchedule(ctx context.Context, id domain.ScheduleID, change func(domain.Schedule) (domain.Schedule, []domain.Event, error)) (domain.Schedule, error)
	RemoveSchedule(ctx context.Context, id domain.ScheduleID, events ...domain.Event) error
}
