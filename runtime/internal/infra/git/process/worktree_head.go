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

	"github.com/Tangerg/flame/sdk/go/capture"
	"github.com/Tangerg/flame/sdk/go/procgroup"
)

const BranchRefPrefix = "refs/heads/"

type WorktreeWrite func(input io.Reader, args ...string) (Result, error)

type WorktreeRefs struct {
	GitDir    string
	CommonDir string
}

func (r WorktreeRefs) WithHead(ctx context.Context, git Executable, directory, expected string, write func(WorktreeWrite) error) (err error) {
	if git.path == "" {
		return ErrUnavailable
	}
	const head = "HEAD"
	prefix, env := worktreeInvocation(directory)
	headArgs := append(prefix, "--git-dir="+r.GitDir)
	linked := r.GitDir != r.CommonDir
	mode := verifyRefTarget
	if linked {
		mode = verifyDirectRef
	}
	check, err := git.prepareRefCheck(ctx, env, headArgs, head, expected, mode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, check.finish()) }()
	leases := []*os.File{check.input}

	// Linked HEAD and its branch can live in separate reftable stores.
	// Holding HEAD first fixes the branch for the second transaction.
	if linked {
		branch, branchErr := git.linkedHeadBranch(ctx, env, headArgs, head)
		if branchErr != nil {
			return branchErr
		}
		if branch != "" {
			common := append(prefix, "--git-dir="+r.CommonDir)
			branchCheck, lockErr := git.prepareRefCheck(ctx, env, common, branch, expected, verifyRefTarget)
			if lockErr != nil {
				return lockErr
			}
			defer func() { err = errors.Join(err, branchCheck.finish()) }()
			leases = append(leases, branchCheck.input)
		}
	}

	return write(func(input io.Reader, args ...string) (Result, error) {
		command := git.gitCommand(ctx, env, append(prefix, args...)...)
		command.Stdin = input
		// The native write keeps its protection even if its parent exits.
		command.ExtraFiles = leases
		return git.run(ctx, command, nil)
	})
}

func (e Executable) linkedHeadBranch(ctx context.Context, env, prefix []string, head string) (string, error) {
	const detachedHeadExit = 1
	symbolic, err := e.Run(ctx, env, nil, append(prefix, "symbolic-ref", "--quiet", "--no-recurse", head)...)
	if err != nil {
		return "", err
	}
	switch symbolic.ExitCode {
	case 0:
		branch := strings.TrimSuffix(string(symbolic.Stdout), "\n")
		if !strings.HasPrefix(branch, BranchRefPrefix) {
			return "", fmt.Errorf("git: worktree HEAD points outside the branch namespace: %q", branch)
		}
		return branch, nil
	case detachedHeadExit:
		return "", nil
	default:
		return "", fmt.Errorf("git symbolic-ref HEAD exited %d: %s", symbolic.ExitCode, strings.TrimSpace(symbolic.Stderr))
	}
}

type refCheckMode string

const (
	verifyDirectRef refCheckMode = "option no-deref\x00"
	verifyRefTarget refCheckMode = ""
)

type refCheck struct {
	command *exec.Cmd
	stop    func() error
	input   *os.File
	stderr  *capture.Writer
}

func (e Executable) prepareRefCheck(ctx context.Context, env, prefix []string, ref, expected string, mode refCheckMode) (_ *refCheck, err error) {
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
	command := e.gitCommand(context.WithoutCancel(ctx), env, args...)
	command.Stdin = reader
	stderr := capture.NewWriter(maxErrorBytes)
	command.Stderr = stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, errors.Join(err, input.Close())
	}
	stop := procgroup.Prepare(command)
	if err := command.Start(); err != nil {
		return nil, errors.Join(err, input.Close())
	}
	check := &refCheck{command: command, stop: stop, input: input, stderr: stderr}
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
	if err := errors.Join(c.input.Close(), c.command.Wait(), c.stop()); err != nil {
		return fmt.Errorf("git update-ref: %w: %s", err, strings.TrimSpace(c.stderr.Diagnostic()))
	}
	return nil
}
