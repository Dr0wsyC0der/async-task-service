package languages

import (
	"context"
	"fmt"

	"github.com/Dr0wsyC0der/async-task-service/internal/runner"
)

// RunC компилирует код в контейнере и запускает программу, если компиляция прошла успешно.
func RunC(ctx context.Context, dockerRunner *runner.DockerRunner, compiler, code string) (runner.RunResult, error) {
	if compiler != "gcc" && compiler != "clang" {
		return runner.RunResult{}, fmt.Errorf("unsupported C compiler: %q", compiler)
	}

	// sh получает исходный код в $1, а выбранный компилятор в $2.
	cmd := []string{
		"sh", "-c",
		`printf '%s' "$1" > /work/main.c &&
         TMPDIR=/work "$2" /work/main.c -o /work/program &&
         exec /work/program`,
		"runner",
		code,
		compiler,
	}

	// Разрешаем запуск бинарника из /work, куда компилятор записывает программу.
	return dockerRunner.Run(ctx, cmd, runner.RunOptions{WorkDirExecutable: true})
}
