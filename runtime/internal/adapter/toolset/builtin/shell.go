package builtin

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/duration"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/shell"
	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	frame "github.com/Tangerg/frame/sdk/go"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/tools/content"
)

func validateShellArguments(s builtincontract.ShellArguments) error {
	if s.Command == "" {
		return fmt.Errorf("%s: command is required", builtincontract.Shell)
	}
	if strings.TrimSpace(s.Description) == "" {
		return fmt.Errorf("%s: description is required", builtincontract.Shell)
	}
	if strings.TrimSpace(s.Description) != s.Description {
		return fmt.Errorf("%s: description must not have surrounding whitespace", builtincontract.Shell)
	}
	if s.RunInBackground && s.AutoBackgroundAfterSeconds != nil {
		return fmt.Errorf("%s: auto_background_after_seconds cannot be used when run_in_background=true", builtincontract.Shell)
	}
	return nil
}

type shellOutputArgs struct {
	ShellID       string                         `json:"shell_id" jsonschema:"required" jsonschema_description:"The shell_id returned by shell."`
	Offset        int64                          `json:"offset,omitzero" jsonschema:"minimum=0" jsonschema_description:"Byte offset to read from. Defaults to 0; pass the previous page's next_offset to continue. Reading the same offset again returns the same page."`
	Wait          bool                           `json:"wait,omitzero" jsonschema_description:"Wait for the command to exit before returning. Use it instead of sleeping between reads, but not for servers or watchers that never exit."`
	TimeoutMillis *duration.PositiveMilliseconds `json:"timeout_millis,omitzero" jsonschema_description:"With wait, the longest to wait in milliseconds before returning the output so far. Omit to wait until the command exits. Only valid with wait."`
}

func (s shellOutputArgs) validate() error {
	if s.ShellID == "" {
		return fmt.Errorf("%s: shell_id is required", builtincontract.ReadShellOutput)
	}
	if !s.Wait && s.TimeoutMillis != nil {
		return fmt.Errorf("%s: timeout_millis requires wait=true", builtincontract.ReadShellOutput)
	}
	return nil
}

type shellIDArgs struct {
	ShellID string `json:"shell_id" jsonschema:"required" jsonschema_description:"The shell_id returned by shell."`
}

func (s shellIDArgs) validate() error {
	if s.ShellID == "" {
		return errors.New("shell_id is required")
	}
	return nil
}

type commandTools struct {
	shells *shell.Registry
}

func BuildShell(shells *shell.Registry) ([]toolcontract.Tool, error) {
	if shells == nil {
		return nil, fmt.Errorf("%s: shells is nil", builtincontract.Shell)
	}
	t := &commandTools{shells: shells}

	shellTool, err := toolcontract.NewFunc[builtincontract.ShellArguments, string](
		toolcontract.FuncConfig{
			Name: string(builtincontract.Shell),
			Description: "Run a shell command in the workspace and return its output, exit code and duration.\n\n" +
				"Use shell for builds, tests, git, package managers and other programs. Read and search files with read, glob and grep rather than cat, head, tail, find, grep, sed or awk, and change files with edit or apply_patch rather than shell redirection.\n\n" +
				"Each call starts a fresh shell in the workspace, so cd, variables and shell options do not carry over to the next call; chain dependent steps with && in one command. " +
				"Output comes back in 256 KiB pages: while has_more_output is true, continue with read_shell_output using shell_id and next_offset, even after the command exits. A command that writes more than 8 MiB of output is stopped.\n\n" +
				fmt.Sprintf("A command still running after auto_background_after_seconds (default %d) moves to the background and returns its shell_id; follow it with read_shell_output or end it with stop_shell. Set run_in_background to start servers and watchers in the background right away.", builtincontract.ShellAutoBackgroundSeconds),
		},
		t.run,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build shell tool: %w", builtincontract.Shell, err)
	}
	outputTool, err := toolcontract.NewFunc[shellOutputArgs, string](
		toolcontract.FuncConfig{
			Name: string(builtincontract.ReadShellOutput),
			Description: "Read output from a command started with shell, one page at a time.\n\n" +
				"Start at offset 0, or at the next_offset of the previous page, and continue while has_more_output is true. Set wait to block until the command exits instead of polling, bounded by timeout_millis. " +
				"Call release_shell once a finished command's output is no longer needed.",
		},
		t.output,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build read_shell_output tool: %w", builtincontract.Shell, err)
	}
	killTool, err := toolcontract.NewFunc[shellIDArgs, string](
		toolcontract.FuncConfig{
			Name:        string(builtincontract.StopShell),
			Description: "Stop a running background command started with shell.",
		},
		t.stop,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build stop_shell tool: %w", builtincontract.Shell, err)
	}
	releaseTool, err := toolcontract.NewFunc[shellIDArgs, string](toolcontract.FuncConfig{
		Name:        string(builtincontract.ReleaseShell),
		Description: "Discard the saved output of a finished shell command when you no longer need it.",
	}, t.release)
	if err != nil {
		return nil, fmt.Errorf("%s: build release_shell tool: %w", builtincontract.ReleaseShell, err)
	}
	return []toolcontract.Tool{shellTool, outputTool, killTool, releaseTool}, nil
}

func (c *commandTools) run(ctx context.Context, a builtincontract.ShellArguments) (string, error) {
	if err := validateShellArguments(a); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	cwd, attached := executionctx.CWD(ctx)
	if !attached {
		return "", fmt.Errorf("%s: no attached Run workspace", builtincontract.Shell)
	}
	sh, err := c.shells.Launch(ctx, executionctx.SessionID(ctx).String(), cwd, a.Command, a.TimeoutMillis.Duration(), executionctx.Isolated(ctx))
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	if a.RunInBackground {
		return c.background(sh)
	}
	after := builtincontract.ShellAutoBackgroundSeconds
	if a.AutoBackgroundAfterSeconds != nil {
		after = *a.AutoBackgroundAfterSeconds
	}
	timer := time.NewTimer(after.Duration())
	defer timer.Stop()
	select {
	case <-sh.Done():
		return c.collect(sh, nil)
	case <-timer.C:
		return c.background(sh)
	case <-ctx.Done():
		return c.cancelForeground(ctx, sh)
	}
}

func (c *commandTools) collect(sh *shell.Shell, cause error) (string, error) {
	output, readErr := c.shells.Collect(sh)
	if errors.Is(readErr, session.ErrShellNotFound) {
		return "", errors.Join(cause, readErr)
	}
	result, resultErr := shellOutputJSON(output)
	return shellResult(result, errors.Join(cause, readErr, resultErr))
}

func (c *commandTools) cancelForeground(ctx context.Context, sh *shell.Shell) (string, error) {
	requested, err := sh.RequestStop()
	if !requested {
		return c.collect(sh, nil)
	}
	if err == nil {
		<-sh.Done()
	}
	return c.collect(sh, errors.Join(frame.ContextError(ctx), err))
}

func (c *commandTools) output(ctx context.Context, a shellOutputArgs) (string, error) {
	if err := a.validate(); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	sessionID := executionctx.SessionID(ctx).String()
	var waitErr error
	if a.Wait {
		sh, err := c.shells.Retained(sessionID, a.ShellID)
		if err != nil {
			return "", pluginsdk.DefiniteToolFailure(err)
		}
		waitErr = waitForShell(ctx, sh, a.TimeoutMillis.Duration())
	}
	output, readErr := c.shells.Read(sessionID, a.ShellID, a.Offset)
	if errors.Is(readErr, session.ErrShellNotFound) || errors.Is(readErr, session.ErrShellOffset) {
		return "", pluginsdk.DefiniteToolFailure(errors.Join(waitErr, readErr))
	}
	result, resultErr := shellOutputJSON(output)
	return shellResult(result, errors.Join(waitErr, readErr, resultErr))
}

func shellOutputJSON(output session.ShellOutput) (string, error) {
	type response struct {
		ShellID    string          `json:"shell_id,omitzero"`
		Status     string          `json:"status"`
		Stdout     content.Content `json:"stdout"`
		Dropped    bool            `json:"output_dropped,omitzero"`
		Offset     int64           `json:"offset"`
		NextOffset int64           `json:"next_offset"`
		HasMore    bool            `json:"has_more_output"`
		ExitCode   *int            `json:"exit_code,omitzero"`
		Killed     bool            `json:"killed,omitzero"`
		Duration   string          `json:"duration,omitzero"`
	}
	result := response{ShellID: output.ShellID, Status: "still running", Stdout: content.New([]byte(output.Text)),
		Dropped: output.Dropped, Offset: output.Offset, NextOffset: output.NextOffset, HasMore: output.HasMore}
	if output.Exit != nil {
		result.Status = "finished (" + output.Exit.Info + ")"
		result.ExitCode = &output.Exit.Code
		result.Killed = output.Exit.Killed
		result.Duration = output.Exit.Duration.String()
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return "", fmt.Errorf("%s: encode background command output: %w", builtincontract.Shell, err)
	}
	return string(encoded), nil
}

func shellResult(result string, cause error) (string, error) {
	if cause == nil || result == "" {
		return result, cause
	}
	callErr, err := toolcontract.NewCallError(toolcontract.CallErrorConfig{
		Cause: cause, Evidence: toolcontract.NewTextOutput(result),
	})
	if err != nil {
		return "", errors.Join(cause, err)
	}
	return "", callErr
}

func (c *commandTools) stop(ctx context.Context, a shellIDArgs) (string, error) {
	if err := a.validate(); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	requested, err := c.shells.Stop(executionctx.SessionID(ctx).String(), a.ShellID)
	switch {
	case errors.Is(err, session.ErrShellNotFound):
		return "", pluginsdk.DefiniteToolFailure(err)
	case err != nil:
		return "", err
	case requested:
		return fmt.Sprintf("Stop requested for background shell %s. Read the retained output to confirm exit.", a.ShellID), nil
	default:
		return fmt.Sprintf("Background shell %s had already exited.", a.ShellID), nil
	}
}

func (c *commandTools) release(ctx context.Context, a shellIDArgs) (string, error) {
	if err := a.validate(); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	if err := c.shells.Release(executionctx.SessionID(ctx).String(), a.ShellID); err != nil {
		if errors.Is(err, session.ErrShellNotFound) || errors.Is(err, session.ErrShellRunning) {
			return "", pluginsdk.DefiniteToolFailure(err)
		}
		return "", err
	}
	return fmt.Sprintf("Released finished shell %s.", a.ShellID), nil
}

func (c *commandTools) background(sh *shell.Shell) (string, error) {
	id, err := c.shells.Retain(sh)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(struct {
		ShellID string          `json:"shell_id"`
		Stdout  content.Content `json:"stdout"`
	}{ShellID: id, Stdout: content.New([]byte(fmt.Sprintf(
		"Background shell %s was accepted. Inspect it with read_shell_output {\"shell_id\":%q} or request a stop with stop_shell {\"shell_id\":%q}.",
		id, id, id)))})
	if err != nil {
		return "", fmt.Errorf("%s: encode background command result: %w", builtincontract.Shell, err)
	}
	return string(b), nil
}

func waitForShell(ctx context.Context, sh *shell.Shell, timeout time.Duration) error {
	var deadline <-chan time.Time
	if timeout > 0 {
		deadline = time.After(timeout)
	}
	select {
	case <-sh.Done():
	case <-deadline:
	case <-ctx.Done():
		return frame.ContextError(ctx)
	}
	return nil
}
