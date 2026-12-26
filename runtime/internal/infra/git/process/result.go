package process

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/environment"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/Tangerg/flame/sdk/go/procgroup"
	"github.com/Tangerg/frame/sdk/go"
)

const (
	maxOutputBytes   = 64 << 20
	maxErrorBytes    = 64 << 10
	processWaitDelay = time.Second
)

var (
	ErrOutputTooLarge = errors.New("process: output too large")
	ErrUnavailable    = errors.New("git: executable unavailable")
)

type Executable struct {
	path        string
	environment []string
	lease       string
}

// Resolve finds Git. Its commands see the environment and what each of them
// adds.
func Resolve(ctx context.Context, name string, environment []string) (Executable, error) {
	if name == "" {
		return Executable{}, nil
	}
	path, err := exec.LookPath(name)
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		return Executable{}, nil
	}
	if err != nil {
		return Executable{}, fmt.Errorf("git: locate executable: %w", err)
	}
	if !filepath.IsAbs(path) {
		return Executable{}, errors.New("git: executable must resolve to an absolute path")
	}
	if runtime.GOOS == "darwin" && path == appleGit {
		path = developerGit(ctx, environment)
	}
	return Executable{path: path, environment: withoutGit(environment)}, nil
}

const appleGit = "/usr/bin/git"

// Apple's Git only starts the one of the selected developer tools. That takes
// longer than most answers read here, and every comparison asks for many.
func developerGit(ctx context.Context, environment []string) string {
	command := exec.CommandContext(ctx, "/usr/bin/xcode-select", "--print-path")
	command.Env = environment
	selected, err := command.Output()
	if err != nil {
		return appleGit
	}
	path := filepath.Join(strings.TrimSuffix(string(selected), "\n"), "usr", "bin", "git")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return appleGit
	}
	return path
}

func (g Executable) Path() string { return g.path }

func (g Executable) Environment() []string { return g.environment }

// Leased returns Git whose commands each hold a lease of the directory.
func (g Executable) Leased(directory string) Executable {
	g.lease = directory
	return g
}

type Result struct {
	Stdout   []byte
	Stderr   string
	ExitCode int
}

func (g Executable) Run(ctx context.Context, overrides []string, input io.Reader, args ...string) (Result, error) {
	if g.path == "" {
		return Result{}, ErrUnavailable
	}
	command := g.gitCommand(ctx, overrides, args...)
	command.Stdin = input
	return g.run(ctx, command)
}

func (g Executable) gitCommand(ctx context.Context, overrides []string, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, g.path, args...)
	command.Env = environment.With(g.environment, overrides...)
	command.WaitDelay = processWaitDelay
	procgroup.Prepare(command)
	command.Cancel = func() error { return procgroup.Stop(command) }
	return command
}

func (g Executable) run(ctx context.Context, command *exec.Cmd) (Result, error) {
	if err := frame.ContextError(ctx); err != nil {
		return Result{}, err
	}
	if g.lease != "" {
		lease, err := filesystem.At(g.lease).LeaseTo(command)
		switch {
		case err == nil:
			defer lease.Release()
		// A system without inherited leases ends the command with its caller.
		case !errors.Is(err, errors.ErrUnsupported):
			return Result{}, fmt.Errorf("process: lease %q to the command: %w", g.lease, err)
		}
	}
	stdout, stdoutWriter, err := os.Pipe()
	if err != nil {
		return Result{}, fmt.Errorf("process: stdout pipe: %w", err)
	}
	defer stdout.Close()
	defer stdoutWriter.Close()
	stderrReader, stderrWriter, err := os.Pipe()
	if err != nil {
		return Result{}, fmt.Errorf("process: stderr pipe: %w", err)
	}
	defer stderrReader.Close()
	defer stderrWriter.Close()
	command.Stdout = stdoutWriter
	command.Stderr = stderrWriter
	if err := command.Start(); err != nil {
		return Result{}, fmt.Errorf("process: start: %w", errors.Join(err, frame.ContextError(ctx)))
	}
	_ = stdoutWriter.Close()
	_ = stderrWriter.Close()
	stop := func() error {
		err := procgroup.Stop(command)
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return err
	}
	var output []byte
	stdoutDone := make(chan error, 1)
	go func() {
		var err error
		output, err = readOutput(ctx, stdout)
		if err != nil {
			err = errors.Join(err, stop())
		}
		stdoutDone <- err
	}()
	stderr := capture.NewWriter(maxErrorBytes)
	stderrDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(stderr, stderrReader)
		if err != nil {
			err = errors.Join(err, stop())
		}
		stderrDone <- err
	}()

	waitErr := command.Wait()
	cleanupErr := stop()
	drainDone := make(chan struct{})
	drain := time.AfterFunc(processWaitDelay, func() {
		defer close(drainDone)
		_ = stdout.Close()
		_ = stderrReader.Close()
	})
	readErr := errors.Join(<-stdoutDone, <-stderrDone)
	if !drain.Stop() {
		<-drainDone
	}
	cancelErr := frame.ContextError(ctx)
	if readErr != nil || cleanupErr != nil || cancelErr != nil {
		return Result{}, errors.Join(readErr, waitErr, cleanupErr, cancelErr)
	}
	stderrText := stderr.Diagnostic()
	if stderr.Truncated() {
		stderrText += "\n... [git stderr truncated] ..."
	}
	result := Result{Stdout: output, Stderr: stderrText}
	if waitErr == nil {
		return result, nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](waitErr); ok {
		result.ExitCode = exit.ExitCode()
		return result, nil
	}
	return Result{}, fmt.Errorf("process: wait: %w", waitErr)
}

func readOutput(ctx context.Context, source io.Reader) ([]byte, error) {
	output, err := io.ReadAll(io.LimitReader(capture.NewReader(ctx, source), maxOutputBytes+1))
	if err != nil {
		err = fmt.Errorf("process: read stdout: %w", err)
	}
	if len(output) > maxOutputBytes {
		err = errors.Join(err, fmt.Errorf("%w: stdout exceeds %d bytes", ErrOutputTooLarge, maxOutputBytes))
	}
	return output, err
}

var parsingLocale = []string{"LC_ALL=C", "LANG=C"}

func (g Executable) At(ctx context.Context, dir string, args ...string) (Result, error) {
	if len(args) > 0 {
		switch args[0] {
		case "status", "diff", "ls-files":
			return g.ObserveWorktree(ctx, dir, func(query WorktreeQuery) (Result, error) {
				return query(nil, args...)
			})
		}
	}
	prefix, env := worktreeInvocation(dir)
	return g.Run(ctx, env, nil, append(prefix, args...)...)
}

const preservePatchWhitespace = "--whitespace=nowarn"

// Read-only status refreshes a private index. A file restored byte-for-byte
// can still have stale stat data in the real index used by apply --index.
func (write WorktreeWrite) RefreshIndex(gitDir, worktree string) error {
	result, err := write(nil, "--git-dir="+gitDir, "--work-tree="+worktree, "update-index", "--refresh")
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("git update-index --refresh exited %d: %s", result.ExitCode, strings.TrimSpace(result.Stderr))
	}
	return nil
}

func (write WorktreeWrite) StagePatch(gitDir, worktree, patch string) (Result, error) {
	return write(strings.NewReader(patch), "--git-dir="+gitDir, "--work-tree="+worktree,
		"apply", "--index", preservePatchWhitespace, "-")
}

func (g Executable) PrepareCheckoutTree(ctx context.Context, repository, head, patch, index string) (string, error) {
	if patch == "" {
		return head, nil
	}
	prefix, env := worktreeInvocation(repository)
	env = append(env, "GIT_INDEX_FILE="+index)
	run := func(input io.Reader, args ...string) (string, error) {
		result, err := g.Run(ctx, env, input, append(prefix, args...)...)
		if err != nil {
			return "", err
		}
		if result.ExitCode != 0 {
			return "", fmt.Errorf("git %s exited %d: %s", args[0], result.ExitCode, strings.TrimSpace(result.Stderr))
		}
		return strings.TrimSuffix(string(result.Stdout), "\n"), nil
	}
	if _, err := run(nil, "read-tree", head); err != nil {
		return "", err
	}
	if _, err := run(strings.NewReader(patch), "apply", "--cached", preservePatchWhitespace, "-"); err != nil {
		return "", err
	}
	return run(nil, "write-tree")
}

func worktreeInvocation(dir string) (prefix, env []string) {
	prefix = []string{"--no-pager", "--no-optional-locks", "-C", dir, "-c", "core.quotepath=false", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull, "-c", "diff.ignoreSubmodules=dirty", "-c", "submodule.recurse=false"}
	env = append([]string{"GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=", "GIT_NO_REPLACE_OBJECTS=1", "GIT_DISCOVERY_ACROSS_FILESYSTEM=1"}, parsingLocale...)
	return prefix, env
}
