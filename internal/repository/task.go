package repository

import (
	"context"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
)

type TaskRepository interface {
	Create(ctx context.Context, task domain.Task) error
	GetByID(id string) (domain.Task, error)
	Complete(id, result string) error
	GetPendingTaskIDs(ctx context.Context, limit int) ([]string, error)
	MarkPublished(ctx context.Context, taskID string) error
	ScheduleRetry(ctx context.Context, taskID string) error
}
