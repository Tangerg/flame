package main

import (
	"context"
	"errors"
	"runtime"

	scriptsandbox "github.com/Tangerg/flame/plugins/sandbox/internal/sandbox"
	"github.com/Tangerg/flame/plugins/sandbox/internal/wire"
	"github.com/Tangerg/flame/sdk/go/sandbox"

	toolshell "github.com/Tangerg/scope/tools/shell"
)

type runner struct{ scratch string }

func (runner) limits(context.Context, struct{}) (wire.Limits, error) {
	return wire.Limits{Available: sandbox.Available(), Platform: runtime.GOOS, MaxScriptBytes: scriptsandbox.MaxScriptBytes, MaxTimeoutMillis: scriptsandbox.MaxTimeoutMillis, RetainedBytesPerStream: sandbox.MaxCommandOutputBytes}, nil
}

// execute changes nothing outside the workspace it removes, so a script that
// was interrupted leaves no outcome to look up.
func (r runner) execute(ctx context.Context, input wire.ExecuteInput) (result scriptsandbox.Result, err error) {
	program, err := scriptsandbox.NewProgram(input.Script, input.TimeoutMillis)
	if err != nil {
		return scriptsandbox.Result{}, err
	}
	workspace, err := sandbox.New(ctx, sandbox.Config{BaseDir: r.scratch, RestrictReads: true}, "")
	if err != nil {
		return scriptsandbox.Result{}, err
	}
	defer func() { err = errors.Join(err, workspace.Shutdown()) }()
	limited, cancel := context.WithTimeout(ctx, program.Timeout())
	defer cancel()
	output, err := workspace.Run(limited, toolshell.Input{Cmd: program.Script()})
	if err != nil {
		return scriptsandbox.Result{}, err
	}
	if err := ctx.Err(); err != nil {
		return scriptsandbox.Result{}, err
	}
	status := scriptsandbox.Completed
	if output.CancellationObserved {
		status = scriptsandbox.TimedOut
	}
	return scriptsandbox.Result{Status: status, ExitCode: output.ExitCode, DurationMillis: output.Duration.Milliseconds(), Stdout: scriptsandbox.Capture(output.Stdout), Stderr: scriptsandbox.Capture(output.Stderr)}, nil
}
