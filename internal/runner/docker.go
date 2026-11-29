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

type DockerRunner struct {
	cli   *client.Client
	image string
}

type RunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int64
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

func (r *DockerRunner) RunPython(ctx context.Context, code string) (result RunResult, err error) {
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pidsLimit := int64(32)
	options := client.ContainerCreateOptions{
		Image: r.image,
		Config: &container.Config{
			Cmd: []string{
				"sh", "-c",
				`printf '%s' "$1" > /work/main.py && exec python3 -B /work/main.py`,
				"runner",
				code,
			},
		},
		HostConfig: &container.HostConfig{
			NetworkMode:    "none",
			ReadonlyRootfs: true,
			Tmpfs: map[string]string{
				"/work": "rw,nosuid,nodev,noexec,size=16m,mode=0700,uid=10001,gid=10001",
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

	created, err := r.cli.ContainerCreate(runCtx, options)
	if err != nil {
		return RunResult{}, err
	}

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

	wait := r.cli.ContainerWait(runCtx, created.ID, client.ContainerWaitOptions{
		Condition: container.WaitConditionNotRunning,
	})

	select {
	case waitErr := <-wait.Error:
		return RunResult{}, waitErr
	case status := <-wait.Result:
		if status.Error != nil {
			return RunResult{}, errors.New(status.Error.Message)
		}
		result.ExitCode = status.StatusCode
	}

	logs, logsErr := r.cli.ContainerLogs(runCtx, created.ID, client.ContainerLogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if logsErr != nil {
		return RunResult{}, logsErr
	}
	defer logs.Close()

	var stdout, stderr bytes.Buffer
	if _, copyErr := stdcopy.StdCopy(&stdout, &stderr, logs); copyErr != nil {
		return RunResult{}, copyErr
	}

	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	return result, nil
}
