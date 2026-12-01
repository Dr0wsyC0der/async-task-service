package runner

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// DockerRunner создаёт временный контейнер для каждой задачи.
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

// Run запускает команду в контейнере, ждёт завершения и собирает вывод.
func (r *DockerRunner) Run(ctx context.Context, cmd []string, opts RunOptions) (result RunResult, err error) {
	// Создание, запуск и чтение вывода делят один пятисекундный таймаут.
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	created, err := r.cli.ContainerCreate(runCtx, r.containerOptions(cmd, opts))
	if err != nil {
		return RunResult{}, err
	}

	// Отдельный контекст позволяет удалить контейнер даже после таймаута запуска.
	// Именованный err сохраняет ошибку удаления вместе с ошибкой выполнения.
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_, removeErr := r.cli.ContainerRemove(
			cleanupCtx,
			created.ID,
			client.ContainerRemoveOptions{Force: true},
		)
		if removeErr != nil {
			err = errors.Join(err, removeErr)
		}
	}()

	if _, startErr := r.cli.ContainerStart(runCtx, created.ID, client.ContainerStartOptions{}); startErr != nil {
		return RunResult{}, startErr
	}

	exitCode, err := r.waitForExit(runCtx, created.ID)
	if err != nil {
		return RunResult{}, err
	}

	// После остановки контейнера читаем весь его вывод.
	stdout, stderr, err := r.readOutput(runCtx, created.ID)
	if err != nil {
		return RunResult{}, err
	}

	result.ExitCode = exitCode
	result.Stdout = stdout
	result.Stderr = stderr

	return result, nil
}

func (r *DockerRunner) containerOptions(cmd []string, opts RunOptions) client.ContainerCreateOptions {
	// /work доступен для записи. Право запуска из него нужно для скомпилированного C-кода.
	workDirMode := "noexec"
	if opts.WorkDirExecutable {
		workDirMode = "exec"
	}
	pidsLimit := int64(32)
	options := client.ContainerCreateOptions{
		Image: r.image,
		Config: &container.Config{
			Cmd: cmd,
		},
		// Ограничения пользовательского контейнера применяет Docker.
		HostConfig: &container.HostConfig{
			NetworkMode:    "none",
			ReadonlyRootfs: true,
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

	// Docker сообщает об ошибке ожидания и о завершении программы по разным каналам.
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

func (r *DockerRunner) readOutput(ctx context.Context, containerID string) (string, string, error) {
	logs, logsErr := r.cli.ContainerLogs(ctx, containerID, client.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if logsErr != nil {
		return "", "", logsErr
	}
	defer logs.Close()

	// StdCopy разделяет поток логов Docker обратно на stdout и stderr.
	var stdout, stderr bytes.Buffer
	if _, copyErr := stdcopy.StdCopy(&stdout, &stderr, logs); copyErr != nil {
		return "", "", copyErr
	}

	return stdout.String(), stderr.String(), nil
}
