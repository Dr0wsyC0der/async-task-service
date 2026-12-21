package main

import (
	"context"
	"encoding/json"
	"errors"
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

const resultQueue = "code.results"

func main() {
	// Сервер метрик продолжает работать, пока воркер восстанавливает подключение к брокеру.
	metricsServer, err := startMetricsServer()
	if err != nil {
		log.Fatalf("start metrics server: %v", err)
	}
	defer metricsServer.Close()

	// После потери канала заново открываем соединения и подписки на обе очереди.
	for {
		if err := run(); err != nil {
			log.Printf("worker stopped: %v; restarting in 3s", err)
		}
		time.Sleep(3 * time.Second)
	}
}

func run() error {
	brokerURL := os.Getenv("RABBITMQ_URL")
	conn, err := amqp.Dial(brokerURL)
	if err != nil {
		return err
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	// Тип и параметры очереди заданий должны совпадать с объявлением в API.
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

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dockerRunner, err := runner.NewDockerRunner(ctx, "async-code-runner:dev")
	if err != nil {
		return fmt.Errorf("initialize Docker runner: %w", err)
	}
	defer dockerRunner.Close()

	resultPublisher, err := queue.NewPublisher(brokerURL, resultQueue)
	if err != nil {
		return fmt.Errorf("create result publisher: %w", err)
	}
	defer resultPublisher.Close()

	failedPublisher, err := queue.NewPublisher(brokerURL, resultQueue+".failed")
	if err != nil {
		return fmt.Errorf("create failed result publisher: %w", err)
	}
	defer failedPublisher.Close()

	// У каждой подписки свой канал AMQP и свой счётчик подтверждений.
	resultChannel, err := conn.Channel()
	if err != nil {
		return err
	}
	defer resultChannel.Close()

	resultDeliveries, err := subscribe(resultChannel, resultQueue)
	if err != nil {
		return err
	}

	deliveries, err := subscribe(ch, q.Name)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 5 * time.Second}
	commitURL := os.Getenv("API_COMMIT_URL")
	token := os.Getenv("WORKER_TOKEN")

	// Пока API принимает результат, первая горутина уже может запускать следующую программу.
	done := make(chan error, 2)
	go func() {
		done <- consume(ctx, deliveries, func(d amqp.Delivery) error {
			return processDelivery(ctx, d, dockerRunner, resultPublisher)
		})
	}()
	go func() {
		done <- consume(ctx, resultDeliveries, func(d amqp.Delivery) error {
			return processResult(ctx, d, client, commitURL, token, failedPublisher)
		})
	}()

	// Если один канал закрылся, останавливаем второй обработчик до закрытия его ресурсов.
	err = <-done
	cancel()
	<-done
	return err
}

func subscribe(ch *amqp.Channel, name string) (<-chan amqp.Delivery, error) {
	// Каждый обработчик получает по одному неподтверждённому сообщению.
	if err := ch.Qos(1, 0, false); err != nil {
		return nil, err
	}
	return ch.Consume(name, "", false, false, false, false, nil)
}

func consume(ctx context.Context, deliveries <-chan amqp.Delivery, handle func(amqp.Delivery) error) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("RabbitMQ delivery channel closed")
			}
			if err := handle(delivery); err != nil {
				return err
			}
		}
	}
}

// processDelivery подтверждает задачу только после передачи результата в code.results.
func processDelivery(
	ctx context.Context,
	delivery amqp.Delivery,
	dockerRunner *runner.DockerRunner,
	resultPublisher *queue.Publisher,
) error {
	var message queue.TaskMessage

	if err := json.Unmarshal(delivery.Body, &message); err != nil || message.TaskID == "" {
		log.Print("invalid JSON or missing task_id")
		return delivery.Nack(false, false)
	}
	log.Printf("received task %s", message.TaskID)
	output := executeWithRetry(ctx, dockerRunner, message)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	result := queue.ResultMessage{
		TaskID: message.TaskID,
		Result: output,
	}

	return publishAndAck(ctx, delivery, resultPublisher, result)
}

// executeWithRetry даёт раннеру до трёх попыток и возвращает диагностику при сбое.
func executeWithRetry(ctx context.Context, dockerRunner *runner.DockerRunner, message queue.TaskMessage) string {
	const maxAttempts = 3
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		output, err := executeTask(ctx, dockerRunner, message)
		if err == nil {
			return output
		}
		if ctx.Err() != nil {
			return ""
		}
		// Превышение лимита времени завершает задачу. Повторяем только сбой раннера.
		if errors.Is(err, context.DeadlineExceeded) {
			return "execution timed out"
		}
		if errors.Is(err, runner.ErrOutputLimit) {
			return "output limit exceeded (1 MiB)"
		}
		log.Printf("task %s: runner attempt %d: %v", message.TaskID, attempt, err)
		if attempt == maxAttempts {
			break
		}
		select {
		case <-time.After(time.Second):
		case <-ctx.Done():
			return ""
		}
	}
	return "code execution failed: runner unavailable"
}

func executeTask(ctx context.Context, dockerRunner *runner.DockerRunner, message queue.TaskMessage) (string, error) {
	var result runner.RunResult
	var err error

	// Гистограмма учитывает каждую попытку запуска поддерживаемого языка.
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

	// В журнал пишем только ID и код выхода. Вывод предназначен для клиента.
	log.Printf("task %s: exit=%d", message.TaskID, result.ExitCode)
	return result.Stdout + result.Stderr, nil
}
