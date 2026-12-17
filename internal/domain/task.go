package domain

import "errors"

type Status string

var ErrTaskNotFound = errors.New("task not found")

const (
	StatusInProgress Status = "in_progress"
	StatusReady      Status = "ready"
)

type Task struct {
	Code     string
	Language string
	Status   Status
	ID       string
	Result   string
}
