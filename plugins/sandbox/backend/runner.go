package main

import (
	"context"
	"errors"
	"runtime"

	"github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	processsandbox "github.com/Tangerg/flame/sdk/go/sandbox"

	toolshell "github.com/Tangerg/scope/tools/shell"
)

type runner struct{ scratch string }

func (runner) limits(context.Context, struct{}) (wire.Limits, error) {
	return wire.Limits{Available: processsandbox.Available(), Platform: runtime.GOOS, MaxScriptBytes: sandbox.MaxScriptBytes, MaxTimeoutMillis: sandbox.MaxTimeoutMillis, RetainedBytesPerStream: processsandbox.MaxCommandOutputBytes}, nil
}

// execute changes nothing outside the workspace it removes, so a script that
// was interrupted leaves no outcome to look up.
func (r runner) execute(ctx context.Context, input wire.ExecuteInput) (result sandbox.Result, err error) {
	program, err := sandbox.NewProgram(input.Script, input.TimeoutMillis)
	if err != nil {
		return sandbox.Result{}, err
	}
	workspace, err := processsandbox.New(ctx, processsandbox.Config{BaseDir: r.scratch, RestrictReads: true}, "")
	if err != nil {
		return sandbox.Result{}, err
	}
	defer func() { err = errors.Join(err, workspace.Shutdown()) }()
	limited, cancel := context.WithTimeout(ctx, program.Timeout())
	defer cancel()
	output, err := workspace.Run(limited, toolshell.Input{Cmd: program.Script()})
	if err != nil {
		return sandbox.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return sandbox.Result{}, err
	}
	status := sandbox.Completed
	if output.CancellationObserved {
		status = sandbox.TimedOut
	}
	return sandbox.Result{Status: status, ExitCode: output.ExitCode, DurationMillis: output.Duration.Milliseconds(), Stdout: sandbox.Capture(output.Stdout), Stderr: sandbox.Capture(output.Stderr)}, nil
}
