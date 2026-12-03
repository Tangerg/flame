package git

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

var (
	ErrNoBase       = errors.New("git: cannot resolve base branch")
	ErrNonUTF8Patch = errors.New("git: raw diff contains text outside UTF-8")
)

func (w Workspace) Diff(ctx context.Context, dir, path string, mode diff.Mode, format diff.Format, budget diff.Budget) (diff.Result, error) {
	comparison, baseline, err := w.resolveComparison(ctx, dir, path, mode)
	if err != nil {
		return diff.Result{}, err
	}
	switch format {
	case diff.Raw:
		output, err := comparison.capture(ctx, w.Command, dir, budget.Bytes)
		if err != nil {
			return diff.Result{}, err
		}
		if !utf8.Valid(output.data) {
			return diff.Result{}, ErrNonUTF8Patch
		}
		return diff.Result{Format: format, Baseline: baseline, Patch: string(output.data)}, nil
	case diff.Rows, diff.Visual:
		if budget.Files <= 0 || budget.Rows <= 0 {
			return diff.Result{}, fmt.Errorf("%w: diff projection requires positive limits", ErrResultTooLarge)
		}
	default:
		return diff.Result{}, fmt.Errorf("git: unsupported diff format %q", format)
	}
	output, err := comparison.capture(ctx, w.Command, dir, budget.Bytes, append(changeSummaryFlags(), "--patch")...)
	if err != nil {
		return diff.Result{}, err
	}
	summary, err := output.summarize(budget.Files)
	if err != nil {
		return diff.Result{}, err
	}
	return parseUnifiedDiff(summary, baseline, format, budget)
}

func (w Workspace) resolveComparison(ctx context.Context, dir, path string, mode diff.Mode) (worktreeComparison, diff.Baseline, error) {
	if mode != diff.Worktree && mode != diff.Base {
		return worktreeComparison{}, diff.Baseline{}, fmt.Errorf("git: unknown diff mode %q", mode)
	}
	baseline, revision, err := w.diffBaseline(ctx, dir, mode)
	if err != nil {
		return worktreeComparison{}, diff.Baseline{}, err
	}
	if err := baseline.Validate(); err != nil {
		return worktreeComparison{}, diff.Baseline{}, err
	}
	return worktreeComparison{revision: revision, path: path, mode: mode}, baseline, nil
}
