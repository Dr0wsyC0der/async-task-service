package domain

import "errors"

// Status показывает, записан ли результат. Диагностика раннера тоже считается результатом.
type Status string

var ErrTaskNotFound = errors.New("task not found")

const (
	StatusInProgress Status = "in_progress"
	StatusReady      Status = "ready"
)

// Task хранит исходный код, выбранный язык и результат выполнения.
type Task struct {
	Code     string
	Language string
	Status   Status
	ID       string
	Result   string
}
