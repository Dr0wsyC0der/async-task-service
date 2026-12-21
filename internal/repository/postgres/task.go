package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TaskRepository хранит задачи и записи об отправке в одной базе PostgreSQL.
type TaskRepository struct {
	pool *pgxpool.Pool
}

func NewTaskRepository(pool *pgxpool.Pool) *TaskRepository {
	return &TaskRepository{
		pool: pool,
	}
}

// Create атомарно сохраняет задачу и её ID в task_outbox.
func (r *TaskRepository) Create(ctx context.Context, task domain.Task) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	// При раннем выходе откатываем обе вставки. После Commit транзакция уже закрыта.
	defer tx.Rollback(ctx)

	const query = `
    INSERT INTO tasks (id, code, language, status, result)
    VALUES ($1, $2, $3, $4, $5)
	`

	_, err = tx.Exec(
		ctx,
		query,
		task.ID,
		[]byte(task.Code),
		task.Language,
		string(task.Status),
		[]byte(task.Result),
	)
	if err != nil {
		return fmt.Errorf("insert task: %w", err)
	}

	const outboxQuery = `
		INSERT INTO task_outbox (task_id)
		VALUES ($1)
	`

	_, err = tx.Exec(ctx, outboxQuery, task.ID)
	if err != nil {
		return fmt.Errorf("insert task into outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}

	return nil
}

func (r *TaskRepository) GetByID(id string) (domain.Task, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
	SELECT id, code, language, status, result
	FROM tasks
	WHERE id = $1
	`

	var task domain.Task
	var code, result []byte
	var status string

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&task.ID,
		&code,
		&task.Language,
		&status,
		&result,
	)

	// Отсутствующую строку отличаем от ошибки подключения или чтения.
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Task{}, domain.ErrTaskNotFound
	}

	if err != nil {
		return domain.Task{}, fmt.Errorf("get task by ID: %w", err)
	}
	task.Code = string(code)
	task.Result = string(result)
	task.Status = domain.Status(status)

	return task, nil
}

func (r *TaskRepository) Complete(id, result string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// При повторной доставке сохраняем первый результат в том же атомарном UPDATE.
	const query = `
		UPDATE tasks
		SET status = $1,
		    result = CASE WHEN status = $1 THEN result ELSE $2 END
		WHERE id = $3
	`

	tag, err := r.pool.Exec(ctx, query, string(domain.StatusReady), []byte(result), id)
	if err != nil {
		return fmt.Errorf("complete task: %w", err)
	}
	// UPDATE без совпадений завершается успешно, поэтому проверяем число затронутых строк.
	if tag.RowsAffected() == 0 {
		return domain.ErrTaskNotFound
	}
	return nil
}
