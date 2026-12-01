package domain

// Session связывает токен, выданный при входе, с ID пользователя.
type Session struct {
	ID     string
	UserID string
}
