package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

// SessionRepository хранит в Redis соответствие токена и ID пользователя.
type SessionRepository struct {
	client *goredis.Client
}

func NewSessionRepository(client *goredis.Client) *SessionRepository {
	return &SessionRepository{client: client}
}

func (r *SessionRepository) Create(session domain.Session) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	key := "session:" + session.ID
	// SetNX записывает ключ, только если он свободен. Нулевой TTL оставляет ключ без срока действия.
	created, err := r.client.SetNX(ctx, key, session.UserID, 0).Result()
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	if !created {
		return fmt.Errorf("session already exists")
	}
	return nil
}

func (r *SessionRepository) GetByID(id string) (domain.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	key := "session:" + id
	userID, err := r.client.Get(ctx, key).Result()
	// Redis возвращает отдельную ошибку для отсутствующего ключа.
	if err == goredis.Nil {
		return domain.Session{}, fmt.Errorf("session not found")
	}
	if err != nil {
		return domain.Session{}, fmt.Errorf("failed to get session: %w", err)
	}
	return domain.Session{ID: id, UserID: userID}, nil
}
