package postgres

import (
	"context"
	"fmt"
	"time"
)

// GetPendingTaskIDs выбирает ID для отправки в порядке наступления следующей попытки.
func (r *TaskRepository) GetPendingTaskIDs(
	ctx context.Context,
	limit int,
) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	const query = `
        SELECT task_id
        FROM task_outbox
        WHERE next_attempt_at <= NOW()
        ORDER BY next_attempt_at, created_at
        LIMIT $1
    `

	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("get pending tasks: %w", err)
	}
	defer rows.Close()

	var ids []string

	for rows.Next() {
		var id string

		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan pending task: %w", err)
		}

		ids = append(ids, id)
	}

	// Next возвращает false и при обрыве чтения. Проверяем, что получили всю выборку.
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending tasks: %w", err)
	}

	return ids, nil
}

// MarkPublished удаляет только запись об отправке. Повторное удаление безопасно.
func (r *TaskRepository) MarkPublished(
	ctx context.Context,
	taskID string,
) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	const query = `
        DELETE FROM task_outbox
        WHERE task_id = $1
    `

	_, err := r.pool.Exec(ctx, query, taskID)
	if err != nil {
		return fmt.Errorf("mark task published: %w", err)
	}

	return nil
}

// ScheduleRetry переносит публикацию на 10 секунд по часам PostgreSQL.
func (r *TaskRepository) ScheduleRetry(
	ctx context.Context,
	taskID string,
) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	const query = `
        UPDATE task_outbox
        SET attempts = attempts + 1,
            next_attempt_at = NOW() + INTERVAL '10 seconds'
        WHERE task_id = $1
    `

	_, err := r.pool.Exec(ctx, query, taskID)
	if err != nil {
		return fmt.Errorf("schedule task retry: %w", err)
	}

	return nil
}
