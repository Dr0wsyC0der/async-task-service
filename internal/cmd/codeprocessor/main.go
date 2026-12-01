package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/cmd/codeprocessor/languages"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/runner"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	// Подключаемся к той же очереди, куда API отправляет задания.
	conn, err := amqp.Dial(os.Getenv("RABBITMQ_URL"))
	if err != nil {
		return err
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	q, err := ch.QueueDeclare(
		os.Getenv("RABBITMQ_QUEUE"),
		true,
		false,
		false,
		false,
		amqp.Table{
			amqp.QueueTypeArg: amqp.QueueTypeQuorum,
		},
	)
	if err != nil {
		return err
	}

	ctx := context.Background()
	dockerRunner, err := runner.NewDockerRunner(ctx, "async-code-runner:dev")
	if err != nil {
		return fmt.Errorf("initialize Docker runner: %w", err)
	}
	defer dockerRunner.Close()

	httpClient := &http.Client{Timeout: 5 * time.Second}
	commitURL := os.Getenv("API_COMMIT_URL")
	workerToken := os.Getenv("WORKER_TOKEN")

	// Передаём autoAck=false, чтобы подтвердить сообщение вручную после сохранения результата.
	deliveries, err := ch.Consume(q.Name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	metricsServer, err := startMetricsServer()
	if err != nil {
		return err
	}
	defer metricsServer.Close()

	// Один воркер обрабатывает сообщения по очереди, пока RabbitMQ держит канал открытым.
	for delivery := range deliveries {
		if err := processDelivery(ctx, delivery, dockerRunner, httpClient, commitURL, workerToken); err != nil {
			return err
		}
	}

	return nil
}

// commitResult передаёт вывод в API. Ответ 204 означает, что результат сохранён.
func commitResult(ctx context.Context, client *http.Client, commitURL, token, taskID, output string) error {
	payload := struct {
		TaskID string `json:"task_id"`
		Result string `json:"result"`
	}{
		TaskID: taskID,
		Result: output,
	}

	body, err := json.Marshal(payload)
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
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("commit returned %s", resp.Status)
	}
	return nil
}

func processDelivery(ctx context.Context, delivery amqp.Delivery, dockerRunner *runner.DockerRunner, httpClient *http.Client, commitURL, workerToken string) error {
	var message queue.TaskMessage

	if err := json.Unmarshal(delivery.Body, &message); err != nil || message.TaskID == "" {
		log.Print("invalid JSON or missing task_id")
		// Повторная доставка не исправит сообщение с неверным форматом.
		return delivery.Nack(false, false)
	}
	log.Printf("received task %s", message.TaskID)
	output, err := executeTask(ctx, dockerRunner, message)
	if err != nil {
		return err
	}
	if err := commitResult(ctx, httpClient, commitURL, workerToken, message.TaskID, output); err != nil {
		return fmt.Errorf("commit task %s: %w", message.TaskID, err)
	}
	// Ack сообщает RabbitMQ, что обработанное сообщение можно удалить из очереди.
	return delivery.Ack(false)
}

// executeTask выбирает команду для языка и измеряет время работы раннера.
func executeTask(ctx context.Context, dockerRunner *runner.DockerRunner, message queue.TaskMessage) (string, error) {
	var result runner.RunResult
	var err error

	startedAt := time.Now()

	switch message.Language {
	case "python":
		result, err = languages.RunPython(ctx, dockerRunner, message.Code)
	case "gcc", "clang":
		result, err = languages.RunC(ctx, dockerRunner, message.Language, message.Code)
	default:
		return fmt.Sprintf("unsupported language: %q", message.Language), nil
	}

	elapsed := time.Since(startedAt).Seconds()
	taskExecutionDuration.WithLabelValues(message.Language).Observe(elapsed)

	if err != nil {
		return "", fmt.Errorf("run %s task %s: %w", message.Language, message.TaskID, err)
	}

	log.Printf("task %s: exit=%d stdout=%q stderr=%q",
		message.TaskID, result.ExitCode, result.Stdout, result.Stderr)
	// Диагностика компилятора или программы попадает в результат вместе с обычным выводом.
	return result.Stdout + result.Stderr, nil
}
