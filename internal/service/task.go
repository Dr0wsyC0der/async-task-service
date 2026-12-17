package service

import (
	"context"
	"fmt"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository"
	"github.com/google/uuid"
)

type TaskPublisher interface {
	Publish(ctx context.Context, message queue.TaskMessage) error
	Ready() error
}

type TaskService struct {
	repo repository.TaskRepository
	publ TaskPublisher
}

func NewTaskService(repo repository.TaskRepository, publ TaskPublisher) *TaskService {
	return &TaskService{repo: repo, publ: publ}
}

func (s *TaskService) CreateTask(ctx context.Context, code, language string) (domain.Task, error) {
	if err := s.publ.Ready(); err != nil {
		return domain.Task{}, fmt.Errorf(
			"%w: %w",
			queue.ErrBrokerUnavailable,
			err,
		)
	}
	task := domain.Task{
		Code:     code,
		Language: language,
		Status:   domain.StatusInProgress,
		ID:       uuid.New().String(),
	}

	err := s.repo.Create(ctx, task)
	if err != nil {
		return domain.Task{}, err
	}

	return task, nil
}

func (s *TaskService) GetTaskStatus(id string) (domain.Status, error) {
	task, err := s.repo.GetByID(id)
	if err != nil {
		return "", err
	}
	return task.Status, nil
}

func (s *TaskService) GetTaskResult(id string) (result string, ready bool, err error) {
	task, err := s.repo.GetByID(id)
	if err != nil {
		return "", false, err
	}
	if task.Status != domain.StatusReady {
		return "", false, nil
	}
	return task.Result, true, nil
}

func (s *TaskService) CompleteTask(taskID, result string) error {
	return s.repo.Complete(taskID, result)
}
