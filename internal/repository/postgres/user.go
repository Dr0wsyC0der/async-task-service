package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserRepository хранит учётные записи в PostgreSQL.
type UserRepository struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

func (r *UserRepository) Create(user domain.User) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const query = `
		INSERT INTO users (id, login, password_hash)
		VALUES ($1, $2, $3)
		ON CONFLICT (login) DO NOTHING
	`

	tag, err := r.pool.Exec(ctx, query, user.ID, user.Login, user.PasswordHash)
	if err != nil {
		return fmt.Errorf("insert user: %w", err)
	}
	// При конфликте логина INSERT пропускает строку, а сервис получает понятную ошибку.
	if tag.RowsAffected() == 0 {
		return domain.ErrUserAlreadyExists
	}
	return nil
}

func (r *UserRepository) GetByLogin(login string) (domain.User, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	const query = `
		SELECT id, login, password_hash
		FROM users
		WHERE login = $1
	`

	var user domain.User
	err := r.pool.QueryRow(ctx, query, login).Scan(
		&user.ID,
		&user.Login,
		&user.PasswordHash,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}

	if err != nil {
		return domain.User{}, fmt.Errorf("get user by login: %w", err)
	}

	return user, nil
}
