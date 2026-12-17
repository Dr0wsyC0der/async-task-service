package languages

import (
	"context"

	"github.com/Dr0wsyC0der/async-task-service/internal/runner"
)

func RunPython(ctx context.Context, dockerRunner *runner.DockerRunner, code string) (runner.RunResult, error) {
	cmd := []string{
		"sh", "-c",
		`printf '%s' "$1" > /work/main.py && exec python3 -B /work/main.py`,
		"runner",
		code,
	}
	return dockerRunner.Run(ctx, cmd, runner.RunOptions{})
}
