package service

import (
	"context"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository"
	"github.com/google/uuid"
)

// TaskPublisher позволяет сервису отправить задание, не работая напрямую с RabbitMQ.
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

// CreateTask сохраняет задачу и передаёт её воркеру через очередь.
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
	// Сначала сохраняем задачу, чтобы воркер мог записать результат даже при быстром выполнении.
	err := s.repo.Create(task)
	if err != nil {
		return domain.Task{}, err
	}
	err = s.publ.Publish(ctx, message)
	if err != nil {
		// Пробуем удалить запись, если публикация задания завершилась ошибкой.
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

// GetTaskResult отличает пустой вывод готовой программы от задачи, которая ещё выполняется.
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

// CompleteTask записывает вывод и переводит задачу в статус ready.
func (s *TaskService) CompleteTask(taskID, result string) error {
	task, err := s.repo.GetByID(taskID)
	if err != nil {
		return err
	}

	task.Result = result
	task.Status = domain.StatusReady

	return s.repo.Update(task)

}
