package memory

import (
	"fmt"
	"sync"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository"
)

type TaskStorage struct {
	tasks map[string]domain.Task
	mu    sync.RWMutex
}

func NewTaskStorage() *TaskStorage {
	return &TaskStorage{
		tasks: make(map[string]domain.Task),
	}
}

func (s *TaskStorage) Create(task domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[task.ID] = task
	return nil
}

func (s *TaskStorage) GetByID(id string) (domain.Task, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, exists := s.tasks[id]
	if !exists {
		return domain.Task{}, fmt.Errorf("task with ID %s not found", id)
	}
	return task, nil
}

func (s *TaskStorage) Update(task domain.Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.tasks[task.ID]
	if !exists {
		return fmt.Errorf("task with ID %s not found", task.ID)
	}
	s.tasks[task.ID] = task
	return nil
}

func (s *TaskStorage) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tasks, id)
	return nil
}

var _ repository.TaskRepository = (*TaskStorage)(nil)
