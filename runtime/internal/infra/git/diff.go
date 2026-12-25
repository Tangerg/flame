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
	result, err := q(input, args...)
	return readCommandOutput(args, result, err, 0)
}

// Compare reads the working tree against the commit its checkout was observed
// at, or against the commit that branched from the base.
func (w Workspace) Compare(ctx context.Context, dir, head string, mode diff.Mode, budget diff.Budget) (diff.Result, error) {
	baseline, err := w.baseline(ctx, dir, head, mode)
	if err != nil {
		return diff.Result{}, err
	}
	if err := baseline.Validate(); err != nil {
		return diff.Result{}, err
	}
	var result diff.Result
	observed, err := w.Command.ObserveWorktree(ctx, dir, func(q process.WorktreeQuery) (process.Result, error) {
		view := treeComparison{query: q, budget: budget, dir: dir}
		value, err := view.compare(mode, baseline, head)
		result = value
		return process.Result{}, err
	})
	if _, err := readCommandOutput([]string{"rev-parse", "--show-toplevel"}, observed, err, 0); err != nil {
		return diff.Result{}, err
	}
	return result, nil
}

type treeComparison struct {
	query  process.WorktreeQuery
	budget diff.Budget
	dir    string
}

const comparedPaths = ":(literal)."

// comparedTrees hold the index and the working tree as objects of the private
// store. Capturing both once keeps renames, summary counts and patch bytes on
// the same sides, including when staged and unstaged edits cancel out.
type comparedTrees struct {
	index, worktree string
	entries         []byte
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

func (v treeComparison) capture(withWorktree bool) (comparedTrees, error) {
	q := v.query
	entries, err := privateRead(q, nil, "ls-files", "--stage", "-z", "--", comparedPaths)
	if err != nil {
		return comparedTrees{}, err
	}
	trees := comparedTrees{entries: entries, conflicts: make(map[string]bool)}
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
			files, err = readUnindexedFiles(q, v.dir, comparedPaths)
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

func (v treeComparison) compare(mode diff.Mode, baseline diff.Baseline, head string) (diff.Result, error) {
	result := diff.Result{Baseline: baseline}
	q := v.query
	trees, err := v.capture(mode != diff.Staged)
	if err != nil {
		return result, err
	}
	result.IndexDigest = fmt.Sprintf("%x", sha256.Sum256(trees.entries))
	result.TreeDigest = trees.digest()
	base := baseline.Commit
	if baseline.Type == diff.BaselineEmptyTree {
		empty, err := privateRead(q, nil, "hash-object", "-w", "-t", "tree", "--stdin")
		if err != nil {
			return result, err
		}
		base = strings.TrimSpace(string(empty))
		head = base
	}
	left, right := base, trees.worktree
	switch mode {
	case diff.Unstaged:
		left = trees.index
	case diff.Staged:
		right = trees.index
	case diff.Worktree, diff.Base:
	default:
		return result, fmt.Errorf("git: unsupported comparison %q", mode)
	}
	var staged, unstaged map[string]bool
	var data []byte
	var reads errgroup.Group
	reads.Go(func() (err error) {
		staged, err = v.paths(head, trees.index)
		return err
	})
	if trees.worktree != "" {
		reads.Go(func() (err error) {
			unstaged, err = v.paths(trees.index, trees.worktree)
			return err
		})
	}
	reads.Go(func() (err error) {
		args := []string{"-c", "diff." + lfsDriver + ".binary=true", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-abbrev", "--relative", "-M"}
		args = append(args, changeSummaryFlags()...)
		data, err = privateRead(q, nil, append(args, "--patch", left, right, "--", comparedPaths)...)
		return err
	})
	if err := reads.Wait(); err != nil {
		return result, err
	}
	if len(data) > v.budget.Bytes {
		return result, ErrResultTooLarge
	}
	summary, err := (worktreeComparisonOutput{data: data, untracked: trees.untracked}).summarize(v.budget.Files)
	if err != nil {
		return result, err
	}
	result.Files, err = parseUnifiedDiff(summary, v.budget)
	if err != nil {
		return result, err
	}
	if err := v.attachDigests(result.Files, summary.files); err != nil {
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
	if mode == diff.Worktree {
		for path := range staged {
			if !seen[path] && unstaged[path] && !trees.conflicts[path] {
				result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusModified, Staged: true, Unstaged: true}})
			}
		}
	}
	for _, path := range trees.repositories {
		result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusUntracked, Repository: true, Unstaged: true}})
	}
	if len(result.Files) > v.budget.Files {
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

func (v treeComparison) paths(left, right string) (map[string]bool, error) {
	paths := make(map[string]bool)
	if left == right {
		return paths, nil
	}
	data, err := privateRead(v.query, nil, "diff", "--relative", "--no-renames", "--name-only", "-z", left, right, "--", comparedPaths)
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
