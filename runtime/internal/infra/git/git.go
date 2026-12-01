package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"github.com/Tangerg/frame"
)

var (
	ErrUnavailable    = process.ErrUnavailable
	ErrNotRepo        = errors.New("git: not a repository")
	ErrResultTooLarge = errors.New("git: result too large")
)

// MetadataDirectory is where a working tree keeps repository state; a
// submodule records it as a file instead of a directory.
const MetadataDirectory = ".git"

type Status string

const (
	StatusAdded     Status = "added"
	StatusModified  Status = "modified"
	StatusDeleted   Status = "deleted"
	StatusRenamed   Status = "renamed"
	StatusUntracked Status = "untracked"
)

const fatalExitCode = 128

type Workspace struct{ Command process.Executable }

func (w Workspace) IsRepo(ctx context.Context, dir string) (bool, error) {
	if err := frame.ContextError(ctx); err != nil {
		return false, fmt.Errorf("git rev-parse --is-inside-work-tree: %w", err)
	}
	args := []string{"rev-parse", "--is-inside-work-tree"}
	// The only expected negative result is identified from Git's stable English
	// diagnostic. Exit 128 alone is not enough: unsafe ownership, corrupt
	// metadata, and an unreadable repository use the same status and must remain
	// observable to the caller.
	result, err := w.Command.At(ctx, dir, args...)
	if err != nil {
		return false, gitProcessError(args, err)
	}
	if result.ExitCode != 0 {
		diagnostic := strings.TrimSpace(result.Stderr)
		if result.ExitCode == fatalExitCode && isNotRepositoryDiagnostic(diagnostic) {
			return false, nil
		}
		return false, gitExitError(args, result.ExitCode, diagnostic)
	}
	return bytes.Equal(bytes.TrimSpace(result.Stdout), []byte("true")), nil
}

func isNotRepositoryDiagnostic(diagnostic string) bool {
	return strings.HasPrefix(diagnostic, "fatal: not a git repository")
}

func (w Workspace) RemoveWorktree(ctx context.Context, commonDir, registration, checkout, expectedHead string) (removed bool, err error) {
	refs := process.WorktreeRefs{GitDir: registration, CommonDir: commonDir}
	err = refs.WithHead(ctx, w.Command, commonDir, expectedHead, func(write process.WorktreeWrite) error {
		// Git's removal guard uses status. A display preference must not hide
		// untracked files from that check.
		args := []string{"-c", "status.showUntrackedFiles=normal", "worktree", "remove", "--", checkout}
		result, err := write(nil, args...)
		_, err = readCommandOutput(args, result, err, -1)
		removed = err == nil
		return err
	})
	return removed, err
}

func (w Workspace) run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return w.runAllowingExitCode(ctx, dir, -1, args...)
}

func (w Workspace) runAllowingExitCode(ctx context.Context, dir string, allowedExitCode int, args ...string) ([]byte, error) {
	result, err := w.Command.At(ctx, dir, args...)
	return readCommandOutput(args, result, err, allowedExitCode)
}

func readCommandOutput(args []string, result process.Result, err error, allowedExitCode int) ([]byte, error) {
	if err != nil {
		return nil, gitProcessError(args, err)
	}
	if result.ExitCode == 0 || result.ExitCode == allowedExitCode {
		return result.Stdout, nil
	}
	return result.Stdout, gitExitError(args, result.ExitCode, strings.TrimSpace(result.Stderr))
}

func gitProcessError(args []string, err error) error {
	command := strings.Join(args, " ")
	if errors.Is(err, exec.ErrNotFound) {
		err = errors.Join(ErrUnavailable, err)
	}
	if errors.Is(err, process.ErrOutputTooLarge) {
		err = errors.Join(ErrResultTooLarge, err)
	}
	return fmt.Errorf("git %s: %w", command, err)
}

func gitExitError(args []string, exitCode int, diagnostic string) error {
	command := strings.Join(args, " ")
	if diagnostic != "" {
		return fmt.Errorf("git %s: %s: exit code %d", command, diagnostic, exitCode)
	}
	return fmt.Errorf("git %s: exit code %d", command, exitCode)
}

func (w Workspace) ListFiles(ctx context.Context, dir, relPath string, maxFiles int) ([]string, error) {
	repository, err := w.IsRepo(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !repository {
		return nil, ErrNotRepo
	}
	args := []string{"ls-files", "--cached", "--deduplicate", "--others", "--exclude-standard", "-z"}
	scope, err := workspacePathspec(dir, relPath)
	if err != nil {
		return nil, err
	}
	args = append(args, "--", scope)
	out, err := w.run(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for path := range bytes.SplitSeq(out, []byte{0}) {
		if len(path) != 0 {
			if maxFiles <= 0 || len(files) >= maxFiles {
				return nil, fmt.Errorf("%w: more than %d workspace files", ErrResultTooLarge, maxFiles)
			}
			files = append(files, string(path))
		}
	}
	return files, nil
}

// Porcelain v1 records read "XY PATH": two status letters, a space, then the path.
