package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/Dr0wsyC0der/async-task-service/internal/domain"
	"github.com/Dr0wsyC0der/async-task-service/internal/queue"
	"github.com/Dr0wsyC0der/async-task-service/internal/service"
)

const (
	maxCodeBytes = 64 * 1024
	maxBodyBytes = 512 * 1024
)

type CreateTaskRequest struct {
	Code     string `json:"code"`
	Language string `json:"language"`
}

type CreateTaskResponse struct {
	ID string `json:"task_id"`
}

type CommitTaskRequest struct {
	TaskID string `json:"task_id"`
	Result string `json:"result"`
}

type TaskStatusResponse struct {
	Status domain.Status `json:"status"`
}

type TaskResultResponse struct {
	Result string `json:"result"`
}

// TaskHandler принимает HTTP-запросы к задачам и делегирует работу сервису.
type TaskHandler struct {
	service *service.TaskService
}

func NewTaskHandler(service *service.TaskService) *TaskHandler {
	return &TaskHandler{service: service}
}

// CreateTask godoc
// @Summary      Create a new task
// @Description  Submit non-empty code in python, gcc, or clang. Code limit: 64 KiB; request body limit: 512 KiB.
// @Tags         tasks
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        request body CreateTaskRequest true "Task data"
// @Success      201 {object} CreateTaskResponse
// @Failure      400 {string} string "Invalid request"
// @Failure      401 {string} string "Missing or invalid session token"
// @Failure      413 {string} string "Request body or source code is too large"
// @Failure      500 {string} string "Internal server error"
// @Failure      503 {string} string "Service temporarily unavailable"
// @Router       /task [post]
func (h *TaskHandler) CreateTask(w http.ResponseWriter, r *http.Request) {
	// Сначала ограничиваем всё тело, после разбора JSON отдельно проверяем размер исходника.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}

		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	var req CreateTaskRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	if len(req.Code) > maxCodeBytes {
		http.Error(w, "code too large", http.StatusRequestEntityTooLarge)
		return
	}

	if strings.TrimSpace(req.Code) == "" {
		http.Error(w, "code cannot be empty", http.StatusBadRequest)
		return
	}

	switch req.Language {
	case "python", "gcc", "clang":
	default:
		http.Error(w, "unsupported language", http.StatusBadRequest)
		return
	}

	task, err := h.service.CreateTask(r.Context(), req.Code, req.Language)
	if err != nil {
		log.Printf("create task: %v", err)

		if errors.Is(err, queue.ErrBrokerUnavailable) {
			http.Error(w, "service temporarily unavailable", http.StatusServiceUnavailable)
			return
		}

		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	// Клиент получает ID сразу и позже узнаёт по нему статус и результат.
	resp := CreateTaskResponse{ID: task.ID}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(resp)
}

// GetTaskStatus godoc
// @Summary      Get task status
// @Description  Returns the current processing status of a task
// @Tags         tasks
// @Produce      json
// @Security     BearerAuth
// @Param        task_id path string true "Task ID"
// @Success      200 {object} TaskStatusResponse
// @Failure      401 {string} string "Missing or invalid session token"
// @Failure      404 {string} string "Task not found"
// @Failure      500 {string} string "Internal server error"
// @Router       /status/{task_id} [get]
func (h *TaskHandler) GetTaskStatus(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("task_id")
	status, err := h.service.GetTaskStatus(taskID)
	if err != nil {
		writeTaskError(w, err)
		return
	}
	resp := TaskStatusResponse{Status: status}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

// GetTaskResult godoc
// @Summary      Get task result
// @Description  Returns the result of a completed task
// @Tags         tasks
// @Produce      json
// @Security     BearerAuth
// @Param        task_id path string true "Task ID"
// @Success      200 {object} TaskResultResponse
// @Success      202 "Task is still processing"
// @Failure      401 {string} string "Missing or invalid session token"
// @Failure      404 {string} string "Task not found"
// @Failure      500 {string} string "Internal server error"
// @Router       /result/{task_id} [get]
func (h *TaskHandler) GetTaskResult(w http.ResponseWriter, r *http.Request) {
	taskID := r.PathValue("task_id")
	result, ready, err := h.service.GetTaskResult(taskID)
	if err != nil {
		writeTaskError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if !ready {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := TaskResultResponse{Result: result}
	json.NewEncoder(w).Encode(resp)
}

// CommitTask принимает готовый результат от воркера.
func (h *TaskHandler) CommitTask(w http.ResponseWriter, r *http.Request) {
	var req CommitTaskRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.TaskID == "" {
		http.Error(w, "task_id is required", http.StatusBadRequest)
		return
	}

	err = h.service.CompleteTask(req.TaskID, req.Result)
	if err != nil {
		writeTaskError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeTaskError(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrTaskNotFound) {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}

	log.Printf("task operation failed: %v", err)

	http.Error(w, "internal server error", http.StatusInternalServerError)
}
