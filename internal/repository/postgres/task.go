package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TaskRepository хранит задачи в PostgreSQL, используя общий пул подключений.
type TaskRepository struct {
	pool *pgxpool.Pool
}

func NewTaskRepository(pool *pgxpool.Pool) *TaskRepository {
	return &TaskRepository{
		pool: pool,
	}
}

func (r *TaskRepository) Create(task domain.Task) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
    INSERT INTO tasks (id, code, language, status, result)
    VALUES ($1, $2, $3, $4, $5)
	`

	// В Go код и результат представлены строками, а в PostgreSQL хранятся как BYTEA.
	_, err := r.pool.Exec(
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

	// Scan записывает колонки по порядку SELECT, поэтому ему нужны адреса переменных.
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&task.ID,
		&code,
		&task.Language,
		&status,
		&result,
	)
	if err != nil {
		return domain.Task{}, fmt.Errorf("get task by ID: %w", err)
	}
	task.Code = string(code)
	task.Result = string(result)
	task.Status = domain.Status(status)

	return task, nil
}

func (r *TaskRepository) Update(task domain.Task) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
		UPDATE tasks
		SET code = $1,
		language = $2,
		status = $3,
		result = $4
		WHERE id = $5
	`

	tag, err := r.pool.Exec(
		ctx,
		query,
		[]byte(task.Code),
		task.Language,
		string(task.Status),
		[]byte(task.Result),
		task.ID,
	)
	if err != nil {
		return fmt.Errorf("update task: %w", err)
	}
	// UPDATE может выполниться без ошибки, даже если такого ID уже нет.
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("task with ID %s not found", task.ID)
	}
	return nil
}

func (r *TaskRepository) Delete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	const query = `
		DELETE FROM tasks
		WHERE id = $1
	`
	_, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}

	return nil
}
