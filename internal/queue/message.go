package queue

// TaskMessage описывает JSON, который API отправляет воркеру через RabbitMQ.
type TaskMessage struct {
	Code     string `json:"code"`
	Language string `json:"language"`
	TaskID   string `json:"task_id"`
}

type ResultMessage struct {
	TaskID string `json:"task_id"`
	Result string `json:"result"`
}
