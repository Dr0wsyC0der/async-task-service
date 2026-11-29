package queue

type TaskMessage struct {
	Code     string `json:"code"`
	Language string `json:"language"`
	TaskID   string `json:"task_id"`
}
