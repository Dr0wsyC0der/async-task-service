package domain

// Status показывает, ждём ли мы результат или он уже сохранён.
type Status string

const (
	StatusInProgress Status = "in_progress"
	StatusReady      Status = "ready"
)

// Task хранит исходный код, состояние задачи и вывод программы.
type Task struct {
	Code     string
	Language string
	Status   Status
	ID       string
	Result   string
}
