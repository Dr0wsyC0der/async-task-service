package runner

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// DockerRunner создаёт временный контейнер для каждой попытки выполнения.
type DockerRunner struct {
	cli   *client.Client
	image string
}

type RunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int64
}

type RunOptions struct {
	WorkDirExecutable bool
}

func NewDockerRunner(ctx context.Context, image string) (*DockerRunner, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return nil, err
	}

	_, err = cli.Ping(ctx, client.PingOptions{})
	if err != nil {
		cli.Close()
		return nil, err
	}

	return &DockerRunner{cli: cli, image: image}, nil
}

func (r *DockerRunner) Close() error {
	return r.cli.Close()
}

// Run читает вывод во время выполнения и удаляет контейнер при выходе.
func (r *DockerRunner) Run(ctx context.Context, cmd []string, opts RunOptions) (result RunResult, err error) {
	// Создание, запуск и чтение вывода делят один пятисекундный таймаут.
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	created, err := r.cli.ContainerCreate(runCtx, r.containerOptions(cmd, opts))
	if err != nil {
		return RunResult{}, err
	}

	defer func() {
		// Отдельный контекст позволяет удалить контейнер даже после таймаута запуска.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, removeErr := r.cli.ContainerRemove(
			cleanupCtx,
			created.ID,
			client.ContainerRemoveOptions{Force: true},
		)
		if removeErr != nil {
			// Сохраняем обе ошибки, если не удалось и выполнить задачу, и удалить контейнер.
			err = errors.Join(err, removeErr)
		}
	}()

	// Подключаемся до запуска, чтобы не потерять вывод короткой программы.
	stream, err := r.cli.ContainerAttach(
		runCtx,
		created.ID,
		client.ContainerAttachOptions{
			Stream: true,
			Stdout: true,
			Stderr: true,
		},
	)
	if err != nil {
		return RunResult{}, err
	}
	defer stream.Close()

	// Закрытие потока прерывает заблокированное чтение при отмене контекста.
	stop := context.AfterFunc(runCtx, stream.Close)
	defer stop()

	if _, startErr := r.cli.ContainerStart(runCtx, created.ID, client.ContainerStartOptions{}); startErr != nil {
		return RunResult{}, startErr
	}

	stdout, stderr, err := readOutput(stream.Reader)
	if runCtx.Err() != nil {
		return RunResult{}, runCtx.Err()
	}
	if err != nil {
		return RunResult{}, err
	}

	exitCode, err := r.waitForExit(runCtx, created.ID)
	if err != nil {
		return RunResult{}, err
	}

	result.ExitCode = exitCode
	result.Stdout = stdout
	result.Stderr = stderr

	return result, nil
}

func (r *DockerRunner) containerOptions(cmd []string, opts RunOptions) client.ContainerCreateOptions {
	workDirMode := "noexec"
	// Временный каталог должен разрешать запуск скомпилированной программы на C.
	if opts.WorkDirExecutable {
		workDirMode = "exec"
	}
	pidsLimit := int64(32)
	options := client.ContainerCreateOptions{
		Image: r.image,
		Config: &container.Config{
			Cmd: cmd,
		},
		HostConfig: &container.HostConfig{
			NetworkMode:    "none",
			ReadonlyRootfs: true,
			// Вывод уже читаем из потока. Отключаем его дублирование в логах Docker.
			LogConfig: container.LogConfig{
				Type: "none",
			},
			Tmpfs: map[string]string{
				"/work": "rw,nosuid,nodev," + workDirMode + ",size=16m,mode=0700,uid=10001,gid=10001",
			},
			CapDrop:     []string{"ALL"},
			SecurityOpt: []string{"no-new-privileges"},
			Resources: container.Resources{
				Memory:    128 * 1024 * 1024,
				NanoCPUs:  500_000_000,
				PidsLimit: &pidsLimit,
			},
		},
	}
	return options
}

func (r *DockerRunner) waitForExit(ctx context.Context, containerID string) (int64, error) {
	wait := r.cli.ContainerWait(ctx, containerID, client.ContainerWaitOptions{
		Condition: container.WaitConditionNotRunning,
	})

	select {
	case waitErr := <-wait.Error:
		return 0, waitErr
	case status := <-wait.Result:
		if status.Error != nil {
			return 0, errors.New(status.Error.Message)
		}
		return status.StatusCode, nil
	}
}

func readOutput(logs io.Reader) (string, string, error) {
	// Оба буфера делят один бюджет вывода для stdout и stderr.
	remaining := maxOutputBytes

	stdout := limitedBuffer{
		remaining: &remaining,
	}

	stderr := limitedBuffer{
		remaining: &remaining,
	}

	if _, err := stdcopy.StdCopy(&stdout, &stderr, logs); err != nil {
		return "", "", err
	}

	return stdout.buffer.String(), stderr.buffer.String(), nil
}
