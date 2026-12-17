package main

import (
	"context"
	"log"
	"net/http"
	"os"

	_ "github.com/Dr0wsyC0der/async-task-service/docs"
	"github.com/Dr0wsyC0der/async-task-service/internal/handler"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository/memory"
	"github.com/Dr0wsyC0der/async-task-service/internal/service"
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title           Code Execution Service API
// @version         1.0
// @description     API for asynchronous code execution tasks.
// @host             localhost:8000
// @BasePath         /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by a space and the session token from POST /login.
func main() {
	publisher, err := queue.NewPublisher(os.Getenv("RABBITMQ_URL"), "code.tasks")
	if err != nil {
		log.Fatalf("open RabbitMQ publisher: %v", err)
	}
	memoryRepo := memory.NewTaskStorage()
	userRepo := memory.NewUserStorage()
	sessionRepo := memory.NewSessionStorage()
	authService := service.NewAuthService(userRepo, sessionRepo)
	taskService := service.NewTaskService(memoryRepo, publisher)
	go taskService.RunRetryLoop(context.Background())
	taskHandler := handler.NewTaskHandler(taskService)
	authHandler := handler.NewAuthHandler(authService)
	mux := http.NewServeMux()

	mux.Handle("POST /task",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.CreateTask)),
	)
	mux.Handle("GET /status/{task_id}",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.GetTaskStatus)),
	)
	mux.Handle("GET /result/{task_id}",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.GetTaskResult)),
	)
	mux.Handle("POST /commit",
		handler.RequireWorkerToken(os.Getenv("WORKER_TOKEN"), http.HandlerFunc(taskHandler.CommitTask)),
	)
	mux.HandleFunc("POST /register", authHandler.Register)
	mux.HandleFunc("POST /login", authHandler.Login)
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if err := publisher.Ready(); err != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)
			return
		}

		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/swagger/", httpSwagger.WrapHandler)
	log.Fatal(http.ListenAndServe(":8000", mux))
}
