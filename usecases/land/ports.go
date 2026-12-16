package land

import (
	"context"

	"github.com/bionis-labs/silly-cone-valley/domain"
)

type Repository interface {
	GetTask(ctx context.Context, id domain.TaskID) (domain.Task, error)
	UpdateTask(ctx context.Context, id domain.TaskID, change func(domain.Task) (domain.Task, []domain.Event, error)) (domain.Task, error)
	GetProject(ctx context.Context, id domain.ProjectID) (domain.Project, error)
	Receipts(ctx context.Context, id domain.TaskID) ([]domain.Receipt, error)
}
