package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/Dr0wsyC0der/async-task-service/docs"
	"github.com/Dr0wsyC0der/async-task-service/internal/handler"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository/postgres"
	"github.com/Dr0wsyC0der/async-task-service/internal/repository/redis"
	"github.com/Dr0wsyC0der/async-task-service/internal/service"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	goredis "github.com/redis/go-redis/v9"
	httpSwagger "github.com/swaggo/http-swagger"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("run: %v", err)
	}
}

// @title           Code Execution Service API
// @version         1.0
// @description     API for asynchronous code execution tasks.
// @host             localhost:8000
// @BasePath         /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Enter Bearer followed by a space and the session token from POST /login.
func run() error {
	// Проверяем PostgreSQL и Redis до запуска HTTP-сервера, чтобы сразу заметить сбой подключения.
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	db, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return fmt.Errorf("create PostgreSQL pool: %w", err)
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err = db.Ping(pingCtx)
	cancel()
	if err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}
	log.Print("PostgreSQL connection ready")

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		return errors.New("REDIS_ADDR is required")
	}

	redisClient := goredis.NewClient(&goredis.Options{
		Addr:                  redisAddr,
		ContextTimeoutEnabled: true,
	})
	defer redisClient.Close()

	redisCtx, cancelRedis := context.WithTimeout(context.Background(), 5*time.Second)
	err = redisClient.Ping(redisCtx).Err()
	cancelRedis()
	if err != nil {
		return fmt.Errorf("ping Redis: %w", err)
	}
	log.Print("Redis connection ready")

	// API публикует задания в RabbitMQ и хранит пользователей, задачи и сессии через репозитории.
	publisher, err := queue.NewPublisher(os.Getenv("RABBITMQ_URL"), "code.tasks")
	if err != nil {
		return fmt.Errorf("open RabbitMQ publisher: %w", err)
	}
	taskRepo := postgres.NewTaskRepository(db)
	userRepo := postgres.NewUserRepository(db)
	sessionRepo := redis.NewSessionRepository(redisClient)

	authService := service.NewAuthService(userRepo, sessionRepo)
	taskService := service.NewTaskService(taskRepo, publisher)
	// Один фоновый цикл отправляет новые задачи и подхватывает записи после рестарта API.
	go taskService.RunRetryLoop(context.Background())
	taskHandler := handler.NewTaskHandler(taskService)
	authHandler := handler.NewAuthHandler(authService)
	mux := http.NewServeMux()

	// Пользовательские маршруты проверяют сессию из Redis.
	mux.Handle("POST /task",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.CreateTask)),
	)
	mux.Handle("GET /status/{task_id}",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.GetTaskStatus)),
	)
	mux.Handle("GET /result/{task_id}",
		handler.RequireSession(sessionRepo, http.HandlerFunc(taskHandler.GetTaskResult)),
	)
	// Воркер сохраняет результат через отдельный маршрут со своим токеном.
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
	mux.Handle("GET /metrics", promhttp.Handler())
	return http.ListenAndServe(":8000", mux)
}
