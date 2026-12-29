package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	toolshell "github.com/Tangerg/scope/tools/shell"
)

const (
	MaxCommandOutputBytes = 256 << 10
	processWaitDelay      = time.Second
)

func (c *Confiner) run(ctx context.Context, dir string, input toolshell.Input) (toolshell.Output, error) {
	if input.Cmd == "" {
		return toolshell.Output{}, errors.New("sandbox: command is required")
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if input.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, input.Timeout)
		defer cancel()
	}
	confined, err := c.Prepare(dir, "/bin/sh", []string{"-c", input.Cmd})
	if err != nil {
		return toolshell.Output{}, err
	}
	cmd := exec.CommandContext(runCtx, confined.Name, confined.Args...)
	cmd.Dir = confined.Dir
	cmd.Env = confined.Env
	procgroup.Prepare(cmd)
	// Cancellation and normal teardown share one signal to the group.
	stop := sync.OnceValue(func() error { return procgroup.Stop(cmd) })
	cmd.Cancel = stop
	cmd.WaitDelay = processWaitDelay
	stdout, stderr := capture.NewWriter(MaxCommandOutputBytes), capture.NewWriter(MaxCommandOutputBytes)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	started := time.Now()
	err = cmd.Run()
	cleanupErr := stop()
	if errors.Is(cleanupErr, os.ErrProcessDone) {
		cleanupErr = nil
	}
	out := toolshell.Output{
		Stdout:               outputWithMarker(stdout),
		Stderr:               outputWithMarker(stderr),
		Duration:             time.Since(started),
		CancellationObserved: runCtx.Err() != nil,
	}
	var runErr error
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		out.ExitCode = exitErr.ExitCode()
	} else if err != nil {
		runErr = fmt.Errorf("sandbox: start command: %w", err)
	}
	return out, errors.Join(runErr, cleanupErr, confined.Close())
}

func outputWithMarker(output *capture.Writer) []byte {
	captured := bytes.Clone(output.Bytes())
	if dropped := output.Dropped(); dropped > 0 {
		return fmt.Appendf(captured, "\n... [%d bytes truncated] ...\n", dropped)
	}
	return captured
}
