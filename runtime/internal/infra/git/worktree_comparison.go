package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"golang.org/x/sync/errgroup"
)

var ErrPatchEncoding = errors.New("git: worktree patch contains invalid UTF-8 bytes")
var ErrUnpatchablePath = errors.New("git: path cannot be represented in a patch")

const maxUntrackedDiffPaths = 10_000

// MatchesTree checks the index and the tracked files against a single index
// snapshot. A concurrent git add must not let the files match a different index.
func (w Workspace) MatchesTree(ctx context.Context, dir, tree string) (bool, error) {
	const different = 1
	result, err := w.Command.ObserveWorktree(ctx, dir, func(query process.WorktreeQuery) (process.Result, error) {
		index, err := query.Run(nil, "diff", "--quiet", "--cached", tree, "--")
		if err != nil || index.ExitCode != 0 {
			return index, err
		}
		return query.Run(nil, "diff", "--quiet", "--")
	})
	if _, err := readCommandOutput([]string{"diff"}, result, err, different); err != nil {
		return false, err
	}
	return result.ExitCode == 0, nil
}

func (w Workspace) WorktreePatch(ctx context.Context, dir, revision string, maxBytes int) (Patch, error) {
	args := []string{"-c", "diff." + lfsDriver + ".binary=true", "diff", "--no-ext-diff", "--no-textconv", "--no-color"}
	args = append(args, changeSummaryFlags()...)
	args = append(args, "--binary", "-M", "--relative", revision, "--", comparedPaths)
	var untracked map[string]struct{}
	result, err := w.Command.ObserveWorktree(ctx, dir, func(query process.WorktreeQuery) (process.Result, error) {
		files, err := readUnindexedFiles(ctx, query, dir, comparedPaths)
		if err != nil {
			return process.Result{}, err
		}
		if len(files.repositories) > 0 {
			return process.Result{}, fmt.Errorf("%w: repository %q inside the working tree", ErrUnpatchablePath, files.repositories[0])
		}
		untracked, err = files.admit(query)
		if err != nil {
			return process.Result{}, err
		}
		return query.Run(nil, args...)
	})
	data, err := readCommandOutput(args, result, err, 0)
	if err != nil {
		return Patch{}, err
	}
	patch := splitComparison(data, untracked)
	if len(patch.Bytes) > maxBytes {
		return Patch{}, fmt.Errorf("%w: diff exceeds %d bytes", ErrResultTooLarge, maxBytes)
	}
	if !utf8.Valid(data) {
		return Patch{}, ErrPatchEncoding
	}
	return patch, nil
}

func (p Patch) Files() ([]diff.PatchFile, error) {
	files, err := p.comparisonFiles(math.MaxInt)
	if err != nil {
		return nil, err
	}
	out := make([]diff.PatchFile, len(files))
	for i, file := range files {
		out[i] = file.PatchFile
	}
	return out, nil
}

// unindexedFiles are what the index alone would report wrongly. Git keeps a
// repository inside the working tree to itself and names only its folder.
type unindexedFiles struct{ unchangedLFS, untracked, repositories []string }

func readUnindexedFiles(ctx context.Context, query process.WorktreeQuery, dir, pathspec string) (files unindexedFiles, err error) {
	var reads errgroup.Group
	reads.Go(func() (err error) {
		files.unchangedLFS, err = unchangedLFSFiles(ctx, query, dir, pathspec)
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
	result, err := query.Run(nil, args...)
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
	result, err := query.Run(nulTerminated(paths), append([]string{"--literal-pathspecs"}, args...)...)
	if err != nil {
		return gitProcessError(args, err)
	}
	if result.ExitCode != 0 {
		return errors.Join(ErrUnpatchablePath, gitExitError(args, result.ExitCode, strings.TrimSpace(result.Stderr)))
	}
	return nil
}
