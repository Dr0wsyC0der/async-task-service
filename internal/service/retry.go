package service

import (
	"context"
	"log"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
)

func (s *TaskService) publishTask(ctx context.Context, id string) {
	task, err := s.repo.GetByID(id)
	if err != nil {
		log.Printf("get pending task %s: %v", id, err)
		return
	}

	if task.Status != domain.StatusReady {
		message := queue.TaskMessage{
			TaskID:   task.ID,
			Code:     task.Code,
			Language: task.Language,
		}

		publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err = s.publ.Publish(publishCtx, message)
		cancel()

		if err != nil {
			log.Printf("publish task %s: %v", id, err)

			if err := s.repo.ScheduleRetry(ctx, id); err != nil {
				log.Printf("schedule retry %s: %v", id, err)
			}

			return
		}
	}

	if err := s.repo.MarkPublished(ctx, id); err != nil {
		log.Printf("mark task published %s: %v", id, err)
	}
}

func (s *TaskService) RunRetryLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			ids, err := s.repo.GetPendingTaskIDs(ctx, 100)
			if err != nil {
				log.Printf("get pending tasks: %v", err)
				continue
			}

			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}

				s.publishTask(ctx, id)
			}
		}
	}
}
