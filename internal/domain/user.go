package domain

import "errors"

var ErrUserAlreadyExists = errors.New("user already exist")

// User хранит данные учётной записи и исключает хеш пароля из JSON.
type User struct {
	ID           string
	Login        string
	PasswordHash string `json:"-"`
}
