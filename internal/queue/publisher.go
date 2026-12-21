package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	amqp "github.com/rabbitmq/amqp091-go"
)

var (
	ErrBrokerUnavailable = errors.New("RabbitMQ unavailable")
	ErrPublishUnknown    = errors.New("publish outcome unknown")
)

// Publisher переиспользует соединение и открывает отдельный канал для каждой публикации.
type Publisher struct {
	mu        sync.Mutex
	conn      *amqp.Connection
	url       string
	queueName string
	closed    bool
}

func NewPublisher(url, queueName string) (*Publisher, error) {
	conn, err := openConnection(url, queueName)
	if err != nil {
		return nil, err
	}

	return &Publisher{
		conn:      conn,
		url:       url,
		queueName: queueName,
	}, nil
}

func openConnection(url, queueName string) (*amqp.Connection, error) {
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

	// При восстановлении соединения повторно объявляем долговечную кворумную очередь.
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

	return conn, nil
}

func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil
	}

	p.closed = true

	if p.conn != nil && !p.conn.IsClosed() {
		return p.conn.Close()
	}

	return nil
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

	conn, err := p.connection()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBrokerUnavailable, err)
	}

	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBrokerUnavailable, err)
	}
	defer ch.Close()
	// Запрашиваем подтверждение приёма сообщения у брокера.
	err = ch.Confirm(false)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBrokerUnavailable, err)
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
		return fmt.Errorf("%w: %w", ErrPublishUnknown, err)
	}

	// Отмена ожидания ещё не означает, что брокер не получил сообщение.
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrPublishUnknown, err)
	}

	if !acked {
		return fmt.Errorf(
			"%w: RabbitMQ did not acknowledge the message",
			ErrPublishUnknown,
		)
	}
	// RabbitMQ отправляет возврат до подтверждения публикации.
	select {
	case _, ok := <-returned:
		if ok {
			return fmt.Errorf(
				"%w: RabbitMQ could not route the message",
				ErrBrokerUnavailable,
			)
		}
	default:
	}
	return nil
}

// connection защищает переподключение мьютексом, чтобы параллельные запросы использовали одно соединение.
func (p *Publisher) connection() (*amqp.Connection, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return nil, errors.New("publisher is closed")
	}

	if p.conn != nil && !p.conn.IsClosed() {
		return p.conn, nil
	}

	conn, err := openConnection(p.url, p.queueName)
	if err != nil {
		return nil, err
	}

	p.conn = conn

	return conn, nil
}

// Ready проверяет доступность брокера и существование очереди без отправки задания.
func (p *Publisher) Ready() error {
	conn, err := p.connection()
	if err != nil {
		return err
	}

	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()

	_, err = ch.QueueInspect(p.queueName)
	return err
}
