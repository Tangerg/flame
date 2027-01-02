package git

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
	"golang.org/x/sync/errgroup"
)

var ErrNoBase = errors.New("git: cannot resolve base branch")

func privateRead(q process.WorktreeQuery, input io.Reader, args ...string) ([]byte, error) {
	result, err := q.Run(input, args...)
	return readCommandOutput(args, result, err, 0)
}

// An approval depends on the local trees alone. Neither a patch nor a
// successful lookup of the upstream is required to identify them.
func (w Workspace) Revision(ctx context.Context, dir, head string) (diff.Revision, error) {
	return w.withTrees(ctx, dir, head, diff.Worktree, func(c treeComparison) (diff.Revision, error) {
		return c.revision, nil
	})
}

func (w Workspace) Status(ctx context.Context, dir, head string) (diff.WorktreeStatus, error) {
	return w.withTrees(ctx, dir, head, diff.Worktree, func(c treeComparison) (diff.WorktreeStatus, error) {
		dirty, err := c.dirty()
		return diff.WorktreeStatus{Revision: c.revision, Dirty: dirty}, err
	})
}

func (w Workspace) Compare(ctx context.Context, dir, head string, mode diff.Mode, budget diff.Budget) (diff.Result, error) {
	return w.withTrees(ctx, dir, head, mode, func(c treeComparison) (diff.Result, error) {
		return c.compare(budget)
	})
}

// All reads of these objects must finish before Git releases the private store.
func (w Workspace) withTrees[T any](ctx context.Context, dir, head string, mode diff.Mode, read func(treeComparison) (T, error)) (T, error) {
	var result T
	baseline, err := w.baseline(ctx, dir, head, mode)
	if err != nil {
		return result, err
	}
	if err := baseline.Validate(); err != nil {
		return result, err
	}
	observed, err := w.Command.ObserveWorktree(ctx, dir, func(q process.WorktreeQuery) (process.Result, error) {
		trees, err := captureTrees(ctx, q, dir, mode != diff.Staged)
		if err != nil {
			return process.Result{}, err
		}
		base := baseline.Commit
		if baseline.Type == diff.BaselineEmptyTree {
			empty, err := privateRead(q, nil, "hash-object", "-w", "-t", "tree", "--stdin")
			if err != nil {
				return process.Result{}, err
			}
			base = strings.TrimSpace(string(empty))
			head = base
		}
		result, err = read(treeComparison{
			query: q, trees: trees, head: head, base: base, mode: mode,
			revision: diff.Revision{Baseline: baseline, IndexDigest: trees.indexDigest, TreeDigest: trees.digest()},
		})
		return process.Result{}, err
	})
	_, err = readCommandOutput([]string{"rev-parse", "--show-toplevel"}, observed, err, 0)
	return result, err
}

type treeComparison struct {
	query      process.WorktreeQuery
	trees      comparedTrees
	head, base string
	revision   diff.Revision
	mode       diff.Mode
}

func (c treeComparison) dirty() (bool, error) {
	trees := c.trees
	if len(trees.conflicts) != 0 || len(trees.repositories) != 0 || trees.index != trees.worktree {
		return true, nil
	}
	// The index spans the repository, but the selected directory may not.
	args := []string{"diff", "--quiet", "--no-ext-diff", "--no-textconv", c.head, trees.index, "--", comparedPaths}
	result, err := c.query.Run(nil, args...)
	if _, err := readCommandOutput(args, result, err, 1); err != nil {
		return false, err
	}
	return result.ExitCode == 1, nil
}

const comparedPaths = ":(literal)."

// comparedTrees hold the index and the working tree as objects of the private
// store. Capturing both once keeps renames, summary counts and patch bytes on
// the same sides, including when staged and unstaged edits cancel out.
type comparedTrees struct {
	index, worktree string
	indexDigest     string
	conflicts       map[string]bool
	untracked       map[string]struct{}
	// repositories inside the working tree are in neither tree.
	repositories []string
}

// digest names the working tree together with what is only named in it.
func (t comparedTrees) digest() string {
	if t.worktree == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(append([]string{t.worktree}, t.repositories...), "\x00"))))
}

func captureTrees(ctx context.Context, q process.WorktreeQuery, dir string, withWorktree bool) (comparedTrees, error) {
	entries, err := privateRead(q, nil, "ls-files", "--stage", "-z", "--", comparedPaths)
	if err != nil {
		return comparedTrees{}, err
	}
	trees := comparedTrees{indexDigest: fmt.Sprintf("%x", sha256.Sum256(entries)), conflicts: make(map[string]bool)}
	var unmerged bytes.Buffer
	for entry := range bytes.SplitSeq(entries, []byte{0}) {
		meta, path, ok := bytes.Cut(entry, []byte{'\t'})
		if ok && !bytes.HasSuffix(meta, []byte(" 0")) && !trees.conflicts[string(path)] {
			trees.conflicts[string(path)] = true
			unmerged.Write(path)
			unmerged.WriteByte(0)
		}
	}
	if unmerged.Len() != 0 {
		if _, err := privateRead(q, &unmerged, "update-index", "--force-remove", "-z", "--stdin"); err != nil {
			return comparedTrees{}, err
		}
	}
	tree := func() (string, error) {
		raw, err := privateRead(q, nil, "write-tree")
		return strings.TrimSpace(string(raw)), err
	}
	var files unindexedFiles
	var reads errgroup.Group
	reads.Go(func() (err error) {
		trees.index, err = tree()
		return err
	})
	if withWorktree {
		reads.Go(func() (err error) {
			files, err = readUnindexedFiles(ctx, q, dir, comparedPaths)
			return err
		})
	}
	if err := reads.Wait(); err != nil {
		return comparedTrees{}, err
	}
	if !withWorktree {
		return trees, nil
	}
	trees.untracked, err = files.admit(q)
	if err != nil {
		return comparedTrees{}, err
	}
	trees.repositories = files.repositories
	if len(entries) != 0 || len(files.untracked) != 0 {
		added := []string{comparedPaths}
		for _, repository := range files.repositories {
			added = append(added, ":(exclude,literal)"+repository)
		}
		if _, err := privateRead(q, nulTerminated(added), "add", "--all", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return comparedTrees{}, err
		}
	}
	trees.worktree, err = tree()
	return trees, err
}

func (c treeComparison) compare(budget diff.Budget) (diff.Result, error) {
	result := diff.Result{Revision: c.revision}
	trees := c.trees
	left, right := c.base, trees.worktree
	switch c.mode {
	case diff.Unstaged:
		left = trees.index
	case diff.Staged:
		right = trees.index
	case diff.Worktree, diff.Base:
	default:
		return result, fmt.Errorf("git: unsupported comparison %q", c.mode)
	}
	var staged, unstaged map[string]bool
	var data []byte
	var reads errgroup.Group
	reads.Go(func() (err error) {
		staged, err = c.paths(c.head, trees.index)
		return err
	})
	if trees.worktree != "" {
		reads.Go(func() (err error) {
			unstaged, err = c.paths(trees.index, trees.worktree)
			return err
		})
	}
	reads.Go(func() (err error) {
		args := []string{"-c", "diff." + lfsDriver + ".binary=true", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-abbrev", "--relative", "-M"}
		args = append(args, changeSummaryFlags()...)
		data, err = privateRead(c.query, nil, append(args, "--patch", left, right, "--", comparedPaths)...)
		return err
	})
	if err := reads.Wait(); err != nil {
		return result, err
	}
	if len(data) > budget.Bytes {
		return result, ErrResultTooLarge
	}
	summary, err := splitComparison(data, trees.untracked).comparisonFiles(budget.Files)
	if err != nil {
		return result, err
	}
	result.Files = make([]diff.File, len(summary))
	for index, change := range summary {
		file := &result.Files[index]
		file.Change = change.Change
		patch := strings.Join(change.Fragments, "")
		file.NonUTF8Patch = !utf8.ValidString(patch)
		if !file.Binary && !file.NonUTF8Patch {
			file.Patch = patch
		}
	}
	if err := c.attachDigests(result.Files, summary, budget.Bytes); err != nil {
		return result, err
	}
	seen := make(map[string]bool)
	for i := range result.Files {
		file := &result.Files[i]
		path := file.Path
		seen[path] = true
		if file.PreviousPath != "" {
			seen[file.PreviousPath] = true
		}
		file.Staged = staged[path] || staged[file.PreviousPath]
		file.Unstaged = unstaged[path] || unstaged[file.PreviousPath]
		if trees.conflicts[path] {
			file.Status = diff.StatusConflict
		}
	}
	for path := range trees.conflicts {
		if !seen[path] {
			result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusConflict, Staged: true, Unstaged: true}})
		}
	}
	if c.mode == diff.Worktree {
		for path := range staged {
			if !seen[path] && unstaged[path] && !trees.conflicts[path] {
				result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusModified, Staged: true, Unstaged: true}})
			}
		}
	}
	for _, path := range trees.repositories {
		result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusUntracked, Repository: true, Unstaged: true}})
	}
	if len(result.Files) > budget.Files {
		return result, ErrResultTooLarge
	}
	for _, file := range result.Files {
		if !utf8.ValidString(file.Path) || !utf8.ValidString(file.PreviousPath) {
			return result, ErrUnpatchablePath
		}
	}
	slices.SortFunc(result.Files, func(a, b diff.File) int { return cmp.Compare(a.Path, b.Path) })
	return result, nil
}

func (c treeComparison) paths(left, right string) (map[string]bool, error) {
	paths := make(map[string]bool)
	if left == right {
		return paths, nil
	}
	data, err := privateRead(c.query, nil, "diff", "--relative", "--no-renames", "--name-only", "-z", left, right, "--", comparedPaths)
	if err != nil {
		return nil, err
	}
	for p := range bytes.SplitSeq(data, []byte{0}) {
		if len(p) > 0 {
			paths[string(p)] = true
		}
	}
	return paths, nil
}
