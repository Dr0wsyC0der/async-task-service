package queue

import (
	"context"
	"encoding/json"
	"errors"

	amqp "github.com/rabbitmq/amqp091-go"
)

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
	return p.publish(ctx, message)
}

func (p *Publisher) PublishResult(ctx context.Context, message ResultMessage) error {
	return p.publish(ctx, message)
}

func (p *Publisher) publish(ctx context.Context, message any) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}

	ch, err := p.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	err = ch.Confirm(false)
	if err != nil {
		return err
	}

	// mandatory возвращает сообщение, если очередь исчезла до публикации.
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	confirmation, err := ch.PublishWithDeferredConfirmWithContext(ctx,
		"",
		p.queueName,
		true,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         payload,
		})

	if err != nil {
		return err
	}

	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !acked {
		return errors.New("RabbitMQ did not acknowledge the message")
	}
	// RabbitMQ отправляет возврат до подтверждения публикации.
	select {
	case _, ok := <-returned:
		if ok {
			return errors.New("RabbitMQ could not route the message")
		}
	default:
	}
	return nil
}
