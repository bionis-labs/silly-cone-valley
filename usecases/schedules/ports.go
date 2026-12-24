package schedules

import (
	"context"
	"time"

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

type Files interface {
	Measure(ctx context.Context, path string, rules []domain.ScheduleRule, now time.Time) (domain.ScheduleReading, error)
}

type Goals interface {
	HasProject(ctx context.Context, project domain.ProjectID) (bool, error)
	UnfinishedScheduled(ctx context.Context, schedule domain.ScheduleID, except domain.GoalID) (int, error)
	SubmitScheduled(ctx context.Context, id domain.GoalID, project domain.ProjectID, brief, data string, schedule domain.ScheduleID) error
}

type Host interface {
	Tell(ctx context.Context, text string) (bool, error)
}

type Environment interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	NewID() string
}
