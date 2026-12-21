package repository

import (
	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
)

// SessionRepository нужен для сохранения токена при входе и его проверки в middleware.
type SessionRepository interface {
	Create(session domain.Session) error
	GetByID(id string) (domain.Session, error)
}
