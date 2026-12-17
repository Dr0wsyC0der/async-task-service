package service

import (
	"context"
	"log"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
)

func (s *TaskService) markPending(taskID string) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	s.pending[taskID] = struct{}{}
}

func (s *TaskService) pendingIDs() []string {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	ids := make([]string, 0, len(s.pending))

	for id := range s.pending {
		ids = append(ids, id)
	}

	return ids
}

func (s *TaskService) removePending(taskID string) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	delete(s.pending, taskID)
}

func (s *TaskService) retryTask(ctx context.Context, id string) {
	task, err := s.repo.GetByID(id)
	if err != nil {
		log.Printf("get pending task %s: %v", id, err)
		return
	}

	if task.Status == domain.StatusReady {
		s.removePending(id)
		return
	}

	message := queue.TaskMessage{
		TaskID:   task.ID,
		Code:     task.Code,
		Language: task.Language,
	}

	publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	err = s.publ.Publish(publishCtx, message)
	if err != nil {
		log.Printf("retry task %s: %v", id, err)
		return
	}

	s.removePending(id)
}

func (s *TaskService) RunRetryLoop(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			for _, id := range s.pendingIDs() {
				if ctx.Err() != nil {
					return
				}

				s.retryTask(ctx, id)
			}
		}
	}
}
