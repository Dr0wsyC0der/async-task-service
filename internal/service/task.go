package service

import (
	"context"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository"
	"github.com/google/uuid"
)

type TaskPublisher interface {
	Publish(ctx context.Context, message queue.TaskMessage) error
}

type TaskService struct {
	repo repository.TaskRepository
	publ TaskPublisher
}

func NewTaskService(repo repository.TaskRepository, publ TaskPublisher) *TaskService {
	return &TaskService{repo: repo, publ: publ}
}

func (s *TaskService) CreateTask(ctx context.Context, code, language string) (domain.Task, error) {
	task := domain.Task{
		Code:     code,
		Language: language,
		Status:   domain.StatusInProgress,
		ID:       uuid.New().String(),
	}
	message := queue.TaskMessage{
		Code:     task.Code,
		Language: task.Language,
		TaskID:   task.ID,
	}
	err := s.repo.Create(task)
	if err != nil {
		return domain.Task{}, err
	}
	err = s.publ.Publish(ctx, message)
	if err != nil {
		s.repo.Delete(task.ID)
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

func (s *TaskService) GetTaskResult(id string) (string, error) {
	task, err := s.repo.GetByID(id)
	if err != nil {
		return "", err
	}
	if task.Status != domain.StatusReady {
		return "", nil
	}
	return task.Result, nil
}
