package languages

import (
	"context"

	"github.com/Dr0wsyC0der/async-task-service/internal/runner"
)

// RunPython записывает код во временный файл и запускает его через Python.
func RunPython(ctx context.Context, dockerRunner *runner.DockerRunner, code string) (runner.RunResult, error) {
	// Пользовательский код приходит как аргумент $1, поэтому sh передаёт его в printf как данные.
	cmd := []string{
		"sh", "-c",
		`printf '%s' "$1" > /work/main.py && exec python3 -B /work/main.py`,
		"runner",
		code,
	}
	return dockerRunner.Run(ctx, cmd, runner.RunOptions{})
}
