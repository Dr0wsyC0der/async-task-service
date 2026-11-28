package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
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

	deliveries, err := ch.Consume(q.Name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	for delivery := range deliveries {
		var message queue.TaskMessage

		if err := json.Unmarshal(delivery.Body, &message); err != nil || message.TaskID == "" {
			log.Print("invalid JSON or missing task_id")
			if err := delivery.Nack(false, false); err != nil {
				return err
			}
			continue
		}

		log.Printf("received task %s", message.TaskID)
		if err := delivery.Ack(false); err != nil {
			return err
		}
	}

	return nil
}
