package builtin

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"

	builtincontract "github.com/Tangerg/flame/packages/go-sdk/builtin"
	pluginsdk "github.com/Tangerg/flame/packages/go-sdk/plugin"
	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
	"github.com/Tangerg/flame/runtime/internal/infra/process/exec"
	"github.com/Tangerg/frame/sdk/go"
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

func shellAutoBackgroundAfter(seconds *int) (time.Duration, error) {
	after := builtincontract.ShellAutoBackgroundSeconds
	if seconds != nil {
		after = *seconds
	}
	if int64(after) > math.MaxInt64/int64(time.Second) {
		return 0, fmt.Errorf("%s: auto_background_after_seconds exceeds duration range", builtincontract.Shell)
	}
	return time.Duration(after) * time.Second, nil
}

type shellOutputArgs struct {
	ShellID       string `json:"shell_id" jsonschema:"required" jsonschema_description:"Original shell id returned by shell."`
	Offset        int64  `json:"offset,omitzero" jsonschema:"minimum=0" jsonschema_description:"Byte offset in the original output. Start at zero and use the returned next_offset for subsequent pages."`
	Wait          bool   `json:"wait,omitzero" jsonschema_description:"Wait for the shell to exit before returning new output. Use this instead of sleep polling; avoid waiting indefinitely on a server or watcher."`
	TimeoutMillis *int   `json:"timeout_millis,omitzero" jsonschema:"minimum=1" jsonschema_description:"When wait=true, maximum milliseconds to wait before returning current output. Omit to wait until exit. Do not pass when wait=false."`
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
	ShellID string `json:"shell_id" jsonschema:"required" jsonschema_description:"Background shell id returned by shell when a long-running command was moved to the background."`
}

func (s shellIDArgs) validate() error {
	if s.ShellID == "" {
		return errors.New("shell_id is required")
	}
	return nil
}

type commandTools struct {
	shells *exec.Shells
}

func BuildShell(shells *exec.Shells) ([]toolcontract.Tool, error) {
	if shells == nil {
		return nil, fmt.Errorf("%s: shells is nil", builtincontract.Shell)
	}
	t := &commandTools{shells: shells}

	shellTool, err := toolcontract.NewFunc[builtincontract.ShellArguments, string](
		toolcontract.FuncConfig{
			Name: string(builtincontract.Shell),
			Description: "Execute a command with the workspace shell. Returns stdout/stderr, exit code, and duration. " +
				"Set description to a concise action label that explains the command's purpose while it runs. " +
				"Avoid `find`, `grep`, `cat`, `head`, `tail`, `sed`, `awk` here — use the dedicated `glob`, `grep`, and `read` tools instead; use `apply_patch` for file changes. Reserve `shell` for operations that genuinely need a shell (build commands, git, package managers, etc.). " +
				"Each invocation starts a fresh shell — `cd`, exported variables, and shell options do not persist between calls. " +
				"Output is read from the beginning in 256 KiB pages. If has_more_output is true, continue with read_shell_output using shell_id and next_offset even after exit. Logs are limited to 8 MiB per command and 64 MiB across retained commands. Exceeding capacity stops the command and reports the retained prefix. " +
				"A command still running after auto_background_after_seconds is moved to the background; continue with read_shell_output or stop_shell. Set run_in_background to background it immediately.",
		},
		t.run,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build shell tool: %w", builtincontract.Shell, err)
	}
	outputTool, err := toolcontract.NewFunc[shellOutputArgs, string](
		toolcontract.FuncConfig{
			Name:        string(builtincontract.ReadShellOutput),
			Description: "Read a page of the original shell output at a byte offset. Read the same offset again to replay a page. Continue with next_offset while has_more_output is true, including after exit. Use release_shell when the command has finished and the log is no longer needed. Set wait=true to wait for exit and use timeout_millis to bound that wait.",
		},
		t.output,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build read_shell_output tool: %w", builtincontract.Shell, err)
	}
	killTool, err := toolcontract.NewFunc[shellIDArgs, string](
		toolcontract.FuncConfig{
			Name:        string(builtincontract.StopShell),
			Description: "Stop one background shell by the shell_id returned from shell.",
		},
		t.kill,
	)
	if err != nil {
		return nil, fmt.Errorf("%s: build stop_shell tool: %w", builtincontract.Shell, err)
	}
	releaseTool, err := toolcontract.NewFunc[shellIDArgs, string](toolcontract.FuncConfig{
		Name:        string(builtincontract.ReleaseShell),
		Description: "Release a finished shell handle and its retained output.",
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
	timeout, err := shellTimeout(a.TimeoutMillis)
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	autoBackgroundAfter, err := shellAutoBackgroundAfter(a.AutoBackgroundAfterSeconds)
	if err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}

	cwd, attached := executionctx.CWD(ctx)
	if !attached {
		return "", fmt.Errorf("%s: no attached Run workspace", builtincontract.Shell)
	}
	id, err := c.shells.Launch(ctx, executionctx.SessionID(ctx).String(), cwd, a.Command, timeout, executionctx.Isolated(ctx))
	if err != nil {
		return "", err
	}
	sh, ok := c.shells.Get(executionctx.SessionID(ctx).String(), id)
	if !ok {
		return "", fmt.Errorf("%s: background shell %s vanished", builtincontract.Shell, id)
	}
	if a.RunInBackground {
		return backgroundedJSON(id)
	}
	timer := time.NewTimer(autoBackgroundAfter)
	defer timer.Stop()
	select {
	case <-sh.Done():
		return c.completed(executionctx.SessionID(ctx), id, nil)
	case <-timer.C:
		return backgroundedJSON(id)
	case <-ctx.Done():
		return c.cancelForeground(ctx, id, sh)
	}
}

func (c *commandTools) completed(sessionID identity.SessionID, id string, cause error) (string, error) {
	output, readErr := c.shells.Read(sessionID.String(), id, 0)
	if output.Exit == nil {
		return "", errors.Join(cause, readErr, fmt.Errorf("%s: completion has no finished output", builtincontract.Shell))
	}
	if !output.HasMore {
		if err := c.shells.Release(sessionID.String(), id); err != nil {
			readErr = errors.Join(readErr, err)
		} else {
			output.ShellID = ""
		}
	}
	result, resultErr := shellOutputJSON(output)
	return shellResult(result, errors.Join(cause, readErr, resultErr))
}

func (c *commandTools) cancelForeground(ctx context.Context, id string, sh *exec.Shell) (string, error) {
	// The command may have finished in the same instant the Run was canceled;
	// select picks a ready case at random, so check Done() before discarding a
	// completed result the user can still use.
	select {
	case <-sh.Done():
		return c.completed(executionctx.SessionID(ctx), id, nil)
	default:
		// Join cleanup before consuming the final output; a cleanup failure must
		// leave its resource in the owner ledger for teardown.
		if _, err := c.shells.Kill(executionctx.SessionID(ctx).String(), id); err != nil && !errors.Is(err, session.ErrShellNotFound) {
			output, readErr := c.shells.Read(executionctx.SessionID(ctx).String(), id, 0)
			result, resultErr := shellOutputJSON(output)
			return shellResult(result, errors.Join(frame.ContextError(ctx),
				fmt.Errorf("%s: stop canceled foreground command %q: %w", builtincontract.Shell, id, err), readErr, resultErr))
		}
		<-sh.Done()
		return c.completed(executionctx.SessionID(ctx), id, frame.ContextError(ctx))
	}
}

func (c *commandTools) output(ctx context.Context, a shellOutputArgs) (string, error) {
	if err := a.validate(); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	sessionID := executionctx.SessionID(ctx).String()
	var waitErr error
	if a.Wait {
		sh, ok := c.shells.Get(sessionID, a.ShellID)
		if !ok {
			return "", pluginsdk.DefiniteToolFailure(session.ErrShellNotFound)
		}
		timeout, err := shellTimeout(a.TimeoutMillis)
		if err != nil {
			return "", pluginsdk.DefiniteToolFailure(err)
		}
		waitErr = waitForShell(ctx, sh, timeout)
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

func (c *commandTools) kill(ctx context.Context, a shellIDArgs) (string, error) {
	if err := a.validate(); err != nil {
		return "", pluginsdk.DefiniteToolFailure(err)
	}
	running, err := c.shells.Kill(executionctx.SessionID(ctx).String(), a.ShellID)
	switch {
	case errors.Is(err, session.ErrShellNotFound):
		return "", pluginsdk.DefiniteToolFailure(err)
	case err != nil:
		return "", fmt.Errorf("%s: kill background shell %q: %w", builtincontract.Shell, a.ShellID, err)
	case running:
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

func backgroundedJSON(id string) (string, error) {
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

func waitForShell(ctx context.Context, sh *exec.Shell, timeout exec.Timeout) error {
	duration, enabled := timeout.Duration()
	if !enabled {
		select {
		case <-sh.Done():
		case <-ctx.Done():
			return frame.ContextError(ctx)
		}
		return nil
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-sh.Done():
	case <-timer.C:
	case <-ctx.Done():
		return frame.ContextError(ctx)
	}
	return nil
}

func shellTimeout(millis *int) (exec.Timeout, error) {
	if millis == nil {
		return exec.Timeout{}, nil
	}
	if *millis <= 0 {
		return exec.Timeout{}, fmt.Errorf("%s: timeout_millis must be positive", builtincontract.Shell)
	}
	if int64(*millis) > math.MaxInt64/int64(time.Millisecond) {
		return exec.Timeout{}, fmt.Errorf("%s: timeout_millis exceeds duration range", builtincontract.Shell)
	}
	timeout, err := exec.NewTimeout(time.Duration(*millis) * time.Millisecond)
	if err != nil {
		return exec.Timeout{}, fmt.Errorf("%s: timeout_millis: %w", builtincontract.Shell, err)
	}
	return timeout, nil
}
