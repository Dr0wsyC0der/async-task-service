package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	amqp "github.com/rabbitmq/amqp091-go"
)

var errCommitTemporary = errors.New("temporary commit failure")

// processResult передаёт вывод в API. Если сохранить его не удалось, отправляет в очередь разбора.
func processResult(
	ctx context.Context,
	delivery amqp.Delivery,
	client *http.Client,
	commitURL, token string,
	failedPublisher *queue.Publisher,
) error {
	var result queue.ResultMessage
	if err := json.Unmarshal(delivery.Body, &result); err != nil || result.TaskID == "" {
		log.Print("invalid result or missing task_id")
		return delivery.Nack(false, false)
	}

	err := commitWithRetry(ctx, client, commitURL, token, result)
	if err == nil {
		return delivery.Ack(false)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Сохраняем результат для разбора, чтобы сбой /commit не зациклил очередь.
	log.Printf("task %s: commit failed: %v", result.TaskID, err)
	return publishAndAck(ctx, delivery, failedPublisher, result)
}

// Подтверждаем исходное сообщение только после передачи результата в следующую очередь.
func publishAndAck(ctx context.Context, delivery amqp.Delivery, publisher *queue.Publisher, result queue.ResultMessage) error {
	publishCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := publisher.PublishResult(publishCtx, result); err != nil {
		return fmt.Errorf("publish result for task %s: %w", result.TaskID, err)
	}
	return delivery.Ack(false)
}

func commitResult(ctx context.Context, client *http.Client, commitURL, token string, result queue.ResultMessage) error {
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, commitURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Временный разрыв соединения с API тоже допускает повторную отправку.
		return fmt.Errorf("%w: %w", errCommitTemporary, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusTooManyRequests ||
		(resp.StatusCode >= 500 && resp.StatusCode < 600) {
		return fmt.Errorf("%w: %s", errCommitTemporary, resp.Status)
	}

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("commit returned %s", resp.Status)
	}
	return nil
}

// commitWithRetry повторяет временные ошибки до трёх попыток с учётом первой.
func commitWithRetry(
	ctx context.Context,
	client *http.Client,
	commitURL, token string,
	result queue.ResultMessage,
) error {
	const maxAttempts = 3

	var err error

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err = commitResult(ctx, client, commitURL, token, result)

		if err == nil {
			return nil
		}

		if !errors.Is(err, errCommitTemporary) || attempt == maxAttempts {
			break
		}

		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return err
}
