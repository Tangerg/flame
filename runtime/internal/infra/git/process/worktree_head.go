package process

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/Tangerg/flame/packages/go-sdk/capture"
)

type WorktreeWrite func(input io.Reader, args ...string) (Result, error)

func WithWorktreeHead(ctx context.Context, repository, registration, expected string, write func(WorktreeWrite) error) (err error) {
	const (
		head             = "HEAD"
		detachedHeadExit = 1
	)
	prefix, env := worktreeInvocation(repository)
	linked := append(prefix, "--git-dir="+registration)
	check, err := prepareRefCheck(ctx, env, linked, head, expected, verifyDirectRef)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, check.finish()) }()
	leases := []*os.File{check.input}

	// A linked HEAD and its branch can live in separate reftable stores.
	// Locking HEAD first fixes the choice of branch for the second check.
	symbolic, err := Run(ctx, env, nil, append(linked, "symbolic-ref", "--quiet", "--no-recurse", head)...)
	if err != nil {
		return err
	}
	switch symbolic.ExitCode {
	case 0:
		branch := strings.TrimSuffix(string(symbolic.Stdout), "\n")
		if !strings.HasPrefix(branch, "refs/heads/") {
			return fmt.Errorf("git: worktree HEAD points outside the branch namespace: %q", branch)
		}
		branchCheck, err := prepareRefCheck(ctx, env, prefix, branch, expected, verifyRefTarget)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, branchCheck.finish()) }()
		leases = append(leases, branchCheck.input)
	case detachedHeadExit:
	default:
		return fmt.Errorf("git symbolic-ref HEAD exited %d: %s", symbolic.ExitCode, strings.TrimSpace(symbolic.Stderr))
	}

	return write(func(input io.Reader, args ...string) (Result, error) {
		command := gitCommand(ctx, env, append(prefix, args...)...)
		command.Stdin = input
		// The native write keeps its protection even if its parent exits.
		command.ExtraFiles = leases
		return runCommand(ctx, command)
	})
}

type refCheckMode string

const (
	verifyDirectRef refCheckMode = "option no-deref\x00"
	verifyRefTarget refCheckMode = ""
)

type refCheck struct {
	command *exec.Cmd
	input   *os.File
	stderr  *capture.Writer
}

func prepareRefCheck(ctx context.Context, env, prefix []string, ref, expected string, mode refCheckMode) (_ *refCheck, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, input, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	// The pipe, rather than the caller's context, owns the prepared transaction.
	args := append(prefix, "update-ref", "--stdin", "-z")
	command := gitCommand(context.WithoutCancel(ctx), env, args...)
	command.Stdin = reader
	stderr := capture.NewWriter(maxErrorBytes)
	command.Stderr = stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, errors.Join(err, input.Close())
	}
	if err := command.Start(); err != nil {
		return nil, errors.Join(err, input.Close())
	}
	check := &refCheck{command: command, input: input, stderr: stderr}
	defer func() {
		if err != nil {
			err = errors.Join(err, check.finish())
		}
	}()
	if _, err := fmt.Fprintf(input, "start\x00%sverify %s\x00%s\x00prepare\x00", mode, ref, expected); err != nil {
		return nil, err
	}
	replies := bufio.NewReader(stdout)
	for _, reply := range []string{"start: ok\n", "prepare: ok\n"} {
		line, err := replies.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git update-ref: waiting for %q: %w", reply, err)
		}
		if line != reply {
			return nil, fmt.Errorf("git update-ref: expected %q, got %q", reply, line)
		}
	}
	return check, nil
}

func (c *refCheck) finish() error {
	// EOF aborts the verify-only transaction and releases the native locks.
	if err := errors.Join(c.input.Close(), c.command.Wait()); err != nil {
		return fmt.Errorf("git update-ref: %w: %s", err, strings.TrimSpace(c.stderr.Diagnostic()))
	}
	return nil
}
