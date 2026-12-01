package queue

import (
	"context"
	"encoding/json"
	"errors"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Publisher держит соединение с RabbitMQ и отправляет задания в указанную очередь.
type Publisher struct {
	conn      *amqp.Connection
	queueName string
}

func NewPublisher(url, queueName string) (*Publisher, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, err
	}
	defer ch.Close()

	// API объявляет очередь с теми же параметрами, что и воркер.
	_, err = ch.QueueDeclare(
		queueName,
		true,
		false,
		false,
		false,
		amqp.Table{
			amqp.QueueTypeArg: amqp.QueueTypeQuorum,
		},
	)
	if err != nil {
		conn.Close()
		return nil, err
	}

	p := Publisher{
		conn:      conn,
		queueName: queueName,
	}
	return &p, nil
}

func (p *Publisher) Close() error {
	return p.conn.Close()
}

func (p *Publisher) Publish(ctx context.Context, message TaskMessage) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}

	ch, err := p.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	// Confirm включает подтверждения от RabbitMQ на этом канале.
	err = ch.Confirm(false)
	if err != nil {
		return err
	}

	// Пустое имя exchange направляет сообщение в очередь по её имени.
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx,
		"",
		p.queueName,
		false,
		false,
		amqp.Publishing{
			ContentType: "application/json",
			Body:        payload,
		})

	if err != nil {
		return err
	}

	// Сервису нужно знать, принял ли брокер задачу, прежде чем вернуть её ID клиенту.
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return errors.New("RabbitMQ did not acknowledge the message")
	}
	return nil
}
