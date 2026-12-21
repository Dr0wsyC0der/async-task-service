package handler

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/Dr0wsyC0der/async-task-service/internal/repository"
)

// RequireSession пропускает запрос к обработчику, если токен есть в хранилище сессий.
func RequireSession(sessions repository.SessionRepository, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		_, err := sessions.GetByID(parts[1])
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireWorkerToken защищает внутренний маршрут токеном из настроек API и воркера.
func RequireWorkerToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || token == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		// При равной длине время сравнения не зависит от того, на какой позиции строки различаются.
		if subtle.ConstantTimeCompare([]byte(parts[1]), []byte(token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}
