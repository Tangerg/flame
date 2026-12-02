package git

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"
)

var (
	ErrNoBase       = errors.New("git: cannot resolve base branch")
	ErrNonUTF8Patch = errors.New("git: raw diff contains text outside UTF-8")
)

type Mode string

const (
	Worktree Mode = "worktree"
	Base     Mode = "base"
)

type RowType string

const (
	RowHunk    RowType = "hunk"
	RowContext RowType = "context"
	RowAdded   RowType = "added"
	RowDeleted RowType = "deleted"
)

type Row struct {
	Type      RowType
	Text      string
	LeftLine  int
	RightLine int
	Code      string
	NoNewline bool
}

type DiffFile struct {
	FileChange
	Rows []Row
}

type BaselineType string

const (
	BaselineHead      BaselineType = "head"
	BaselineMergeBase BaselineType = "mergeBase"
	BaselineEmptyTree BaselineType = "emptyTree"
)

type Baseline struct {
	Type   BaselineType
	Commit string
}

type DiffResult struct {
	Baseline  Baseline
	Files     []DiffFile
	Patch     string
	Truncated bool
}

type Projection string

const (
	Rows   Projection = "rows"
	Visual Projection = "visual"
)

type RawDiffResult struct {
	Baseline Baseline
	Patch    string
}

type DiffBudget struct {
	Files int
	Rows  int
	Bytes int
}

func (w Workspace) Diff(ctx context.Context, dir, relPath string, mode Mode, projection Projection, budget DiffBudget) (DiffResult, error) {
	if projection != Rows && projection != Visual {
		return DiffResult{}, fmt.Errorf("git: unsupported diff projection %q", projection)
	}
	if budget.Files <= 0 || budget.Rows <= 0 {
		return DiffResult{}, fmt.Errorf("%w: diff projection requires positive limits", ErrResultTooLarge)
	}
	comparison, baseline, err := w.resolveComparison(ctx, dir, relPath, mode)
	if err != nil {
		return DiffResult{}, err
	}
	output, err := comparison.capture(ctx, w.Command, dir, budget.Bytes, append(changeSummaryFlags(), "--patch")...)
	if err != nil {
		return DiffResult{}, err
	}
	summary, err := output.summarize(budget.Files)
	if err != nil {
		return DiffResult{}, err
	}
	parsed, err := parseUnifiedDiff(summary, budget.Rows, projection == Rows)
	if err != nil {
		return DiffResult{}, err
	}
	return DiffResult{Baseline: baseline, Files: parsed.files, Truncated: parsed.truncated, Patch: parsed.patch}, nil
}

func (w Workspace) RawDiff(ctx context.Context, dir, relPath string, mode Mode, maxBytes int) (RawDiffResult, error) {
	comparison, baseline, err := w.resolveComparison(ctx, dir, relPath, mode)
	if err != nil {
		return RawDiffResult{}, err
	}
	output, err := comparison.capture(ctx, w.Command, dir, maxBytes)
	if err != nil {
		return RawDiffResult{}, err
	}
	if !utf8.Valid(output.data) {
		return RawDiffResult{}, ErrNonUTF8Patch
	}
	return RawDiffResult{Baseline: baseline, Patch: string(output.data)}, nil
}

func (w Workspace) resolveComparison(ctx context.Context, dir, relPath string, mode Mode) (worktreeComparison, Baseline, error) {
	baseline, revision, err := w.diffBaseline(ctx, dir, mode)
	if err != nil {
		return worktreeComparison{}, Baseline{}, err
	}
	return worktreeComparison{
		revision: revision, path: relPath, mode: mode,
	}, baseline, nil
}
