package service

import (
	"context"
	"errors"
	"log"
	"sync"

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

	pendingMu sync.Mutex
	pending   map[string]struct{}
}

func NewTaskService(repo repository.TaskRepository, publ TaskPublisher) *TaskService {
	return &TaskService{repo: repo, publ: publ, pending: make(map[string]struct{})}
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

	if errors.Is(err, queue.ErrPublishUnknown) {
		log.Printf("task %s: publish outcome unknown: %v", task.ID, err)

		s.markPending(task.ID)
		return task, nil
	}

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
