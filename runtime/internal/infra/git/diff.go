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
)

var ErrNoBase = errors.New("git: cannot resolve base branch")

func privateRead(q process.WorktreeQuery, input io.Reader, args ...string) ([]byte, error) {
	result, err := q(input, args...)
	return readCommandOutput(args, result, err, 0)
}

func (w Workspace) Compare(ctx context.Context, dir string, mode diff.Mode, budget diff.Budget) (diff.Result, error) {
	baseline, revision, err := w.diffBaseline(ctx, dir, mode)
	if err != nil {
		return diff.Result{}, err
	}
	if err := baseline.Validate(); err != nil {
		return diff.Result{}, err
	}
	var result diff.Result
	observed, err := w.Command.ObserveWorktree(ctx, dir, func(q process.WorktreeQuery) (process.Result, error) {
		view := treeComparison{query: q, budget: budget, dir: dir}
		value, err := view.compare(mode, baseline, revision)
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

// The index, object database and HEAD used here belong to ObserveWorktree.
// Capturing both trees once keeps renames, summary counts and patch bytes
// on the same sides, including when staged and unstaged edits cancel out.
func (v treeComparison) compare(mode diff.Mode, baseline diff.Baseline, revision string) (diff.Result, error) {
	const here = ":(literal)."
	result := diff.Result{Baseline: baseline}
	q := v.query
	indexEntries, err := privateRead(q, nil, "ls-files", "--stage", "-z", "--", here)
	if err != nil {
		return result, err
	}
	result.IndexDigest = fmt.Sprintf("%x", sha256.Sum256(indexEntries))
	conflicts := make(map[string]bool)
	var unmerged bytes.Buffer
	for entry := range bytes.SplitSeq(indexEntries, []byte{0}) {
		meta, path, ok := bytes.Cut(entry, []byte{'\t'})
		if ok && !bytes.HasSuffix(meta, []byte(" 0")) && !conflicts[string(path)] {
			conflicts[string(path)] = true
			unmerged.Write(path)
			unmerged.WriteByte(0)
		}
	}
	if unmerged.Len() != 0 {
		if _, err := privateRead(q, &unmerged, "update-index", "--force-remove", "-z", "--stdin"); err != nil {
			return result, err
		}
	}
	if baseline.Type == diff.BaselineEmptyTree {
		if _, err := privateRead(q, nil, "hash-object", "-w", "-t", "tree", "--stdin"); err != nil {
			return result, err
		}
	}
	tree := func() (string, error) {
		raw, err := privateRead(q, nil, "write-tree")
		return strings.TrimSpace(string(raw)), err
	}
	index, err := tree()
	if err != nil {
		return result, err
	}
	head := revision
	if mode == diff.Base {
		raw, err := privateRead(q, nil, "rev-parse", "--verify", "HEAD")
		if err != nil {
			return result, err
		}
		head = strings.TrimSpace(string(raw))
	}
	var untracked map[string]struct{}
	var worktree string
	if mode != diff.Staged {
		if err := recognizeUnchangedLFSFiles(q, v.dir, here); err != nil {
			return result, err
		}
		paths, err := untrackedPaths(q, here)
		if err != nil {
			return result, err
		}
		if err := includeUntrackedPaths(q, paths); err != nil {
			return result, err
		}
		untracked = make(map[string]struct{}, len(paths))
		for _, path := range paths {
			untracked[path] = struct{}{}
		}
		if len(indexEntries) != 0 || len(paths) != 0 {
			if _, err := privateRead(q, nil, "add", "--all", "--", here); err != nil {
				return result, err
			}
		}
		worktree, err = tree()
		if err != nil {
			return result, err
		}
		result.TreeDigest = fmt.Sprintf("%x", sha256.Sum256([]byte(worktree)))
	}
	left, right := revision, worktree
	switch mode {
	case diff.Unstaged:
		left = index
	case diff.Staged:
		right = index
	case diff.Worktree, diff.Base:
	default:
		return result, fmt.Errorf("git: unsupported comparison %q", mode)
	}
	staged, err := v.paths(head, index)
	if err != nil {
		return result, err
	}
	var unstaged map[string]bool
	if worktree != "" {
		unstaged, err = v.paths(index, worktree)
		if err != nil {
			return result, err
		}
	}
	args := []string{"-c", "diff." + lfsDriver + ".binary=true", "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-abbrev", "--relative", "-M"}
	args = append(args, changeSummaryFlags()...)
	data, err := privateRead(q, nil, append(args, "--patch", left, right, "--", here)...)
	if err != nil {
		return result, err
	}
	if len(data) > v.budget.Bytes {
		return result, ErrResultTooLarge
	}
	summary, err := (worktreeComparisonOutput{data: data, untracked: untracked}).summarize(v.budget.Files)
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
		if conflicts[path] {
			file.Status = diff.StatusConflict
		}
	}
	for path := range conflicts {
		if !seen[path] {
			result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusConflict, Staged: true, Unstaged: true}})
		}
	}
	if mode == diff.Worktree {
		for path := range staged {
			if !seen[path] && unstaged[path] && !conflicts[path] {
				result.Files = append(result.Files, diff.File{Change: diff.Change{Path: path, Status: diff.StatusModified, Staged: true, Unstaged: true}})
			}
		}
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
	data, err := privateRead(v.query, nil, "diff", "--relative", "--no-renames", "--name-only", "-z", left, right, "--", ":(literal).")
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
