package main

import (
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// taskExecutionDuration собирает распределение времени выполнения отдельно для каждого транслятора.
var taskExecutionDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Name: "codeprocessor_task_execution_duration_seconds",
		Help: "Time spent executing a code task in the runner.",
	},
	[]string{"translator"},
)

// startMetricsServer запускает отдельный HTTP-сервер для опроса воркера из Prometheus.
func startMetricsServer() (*http.Server, error) {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())

	listener, err := net.Listen("tcp", ":9101")
	if err != nil {
		return nil, fmt.Errorf("listen for metrics: %w", err)
	}

	server := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Serve блокирует горутину, поэтому запускаем его параллельно с чтением очереди.
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve metrics: %v", err)
		}
	}()

	return server, nil
}
