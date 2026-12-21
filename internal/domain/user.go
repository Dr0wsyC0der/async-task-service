package domain

import "errors"

var (
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrUserNotFound      = errors.New("user not found")
)

// User хранит данные учётной записи и исключает хеш пароля из JSON.
type User struct {
	ID           string
	Login        string
	PasswordHash string `json:"-"`
}
