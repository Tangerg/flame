package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"golang.org/x/sync/errgroup"
)

var ErrUnpatchablePath = errors.New("git: path cannot be represented in a patch")

const maxUntrackedDiffPaths = 10_000

type worktreeComparison struct {
	revision string
	path     string
	mode     diff.Mode
}

type worktreeComparisonOutput struct {
	data      []byte
	untracked map[string]struct{}
}

func (o worktreeComparisonOutput) status(path string, status diff.Status) diff.Status {
	if _, untracked := o.untracked[path]; untracked && status == diff.StatusAdded {
		return diff.StatusUntracked
	}
	return status
}

func (w Workspace) WorktreePatch(ctx context.Context, dir, revision string, maxBytes int) ([]byte, error) {
	comparison := worktreeComparison{revision: revision, mode: diff.Worktree}
	output, err := comparison.capture(ctx, w.Command, dir, maxBytes, "--binary")
	return output.data, err
}

func (comparison worktreeComparison) capture(ctx context.Context, command process.Executable, dir string, maxBytes int, flags ...string) (worktreeComparisonOutput, error) {
	if maxBytes <= 0 {
		return worktreeComparisonOutput{}, fmt.Errorf("%w: diff requires a positive byte limit", ErrResultTooLarge)
	}
	output, err := comparison.read(ctx, command, dir, flags...)
	if err != nil {
		return worktreeComparisonOutput{}, err
	}
	if len(output.data) > maxBytes {
		return worktreeComparisonOutput{}, fmt.Errorf("%w: diff exceeds %d bytes", ErrResultTooLarge, maxBytes)
	}
	return output, nil
}

func (comparison worktreeComparison) read(ctx context.Context, command process.Executable, dir string, flags ...string) (worktreeComparisonOutput, error) {
	pathspec, err := workspacePathspec(dir, comparison.path)
	if err != nil {
		return worktreeComparisonOutput{}, err
	}
	args := append([]string{"-c", "diff." + lfsDriver + ".binary=true", "diff", "--no-ext-diff", "--no-textconv", "--no-color"}, flags...)
	args = append(args, "-M", "--relative", comparison.revision, "--", pathspec)
	var untracked map[string]struct{}
	result, err := command.ObserveWorktree(ctx, dir, func(query process.WorktreeQuery) (process.Result, error) {
		if comparison.mode == diff.Worktree {
			files, err := readUnindexedFiles(query, dir, pathspec)
			if err != nil {
				return process.Result{}, err
			}
			if len(files.repositories) > 0 {
				return process.Result{}, fmt.Errorf("%w: repository %q inside the working tree", ErrUnpatchablePath, files.repositories[0])
			}
			if untracked, err = files.admit(query); err != nil {
				return process.Result{}, err
			}
		}
		return query(nil, args...)
	})
	data, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return worktreeComparisonOutput{}, err
	}
	return worktreeComparisonOutput{data: data, untracked: untracked}, nil
}

// unindexedFiles are what the index alone would report wrongly. Git keeps a
// repository inside the working tree to itself and names only its folder.
type unindexedFiles struct{ unchangedLFS, untracked, repositories []string }

func readUnindexedFiles(query process.WorktreeQuery, dir, pathspec string) (files unindexedFiles, err error) {
	var reads errgroup.Group
	reads.Go(func() (err error) {
		files.unchangedLFS, err = unchangedLFSFiles(query, dir, pathspec)
		return err
	})
	reads.Go(func() (err error) {
		files.untracked, files.repositories, err = untrackedPaths(query, pathspec)
		return err
	})
	err = reads.Wait()
	return files, err
}

// admit writes them to the private index and returns the untracked ones.
func (f unindexedFiles) admit(query process.WorktreeQuery) (map[string]struct{}, error) {
	if err := assumeUnchanged(query, f.unchangedLFS); err != nil {
		return nil, err
	}
	if err := includeUntrackedPaths(query, f.untracked); err != nil {
		return nil, err
	}
	untracked := make(map[string]struct{}, len(f.untracked))
	for _, path := range f.untracked {
		untracked[path] = struct{}{}
	}
	return untracked, nil
}

func untrackedPaths(query process.WorktreeQuery, pathspec string) (files, repositories []string, err error) {
	args := []string{"ls-files", "--others", "--exclude-standard", "-z", "--", pathspec}
	result, err := query(nil, args...)
	out, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return nil, nil, err
	}
	for raw := range bytes.SplitSeq(out, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		path := string(raw)
		if !filepath.IsLocal(path) {
			return nil, nil, fmt.Errorf("git: untracked path %q lies outside the working tree", path)
		}
		if len(files)+len(repositories) >= maxUntrackedDiffPaths {
			return nil, nil, fmt.Errorf("%w: more than %d untracked diff paths", ErrResultTooLarge, maxUntrackedDiffPaths)
		}
		if folder, repository := strings.CutSuffix(path, "/"); repository {
			repositories = append(repositories, folder)
		} else {
			files = append(files, path)
		}
	}
	return files, repositories, nil
}

func includeUntrackedPaths(query process.WorktreeQuery, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := []string{"add", "--intent-to-add", "--pathspec-from-file=-", "--pathspec-file-nul"}
	result, err := query(nulTerminated(paths), append([]string{"--literal-pathspecs"}, args...)...)
	if err != nil {
		return gitProcessError(args, err)
	}
	if result.ExitCode != 0 {
		return errors.Join(ErrUnpatchablePath, gitExitError(args, result.ExitCode, strings.TrimSpace(result.Stderr)))
	}
	return nil
}
