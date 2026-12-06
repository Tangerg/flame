package git

import (
	"context"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
)

func (w Workspace) diffBaseline(ctx context.Context, dir string, mode diff.Mode) (diff.Baseline, string, error) {
	repository, err := w.IsRepo(ctx, dir)
	if err != nil {
		return diff.Baseline{}, "", err
	}
	if !repository {
		return diff.Baseline{}, "", ErrNotRepo
	}
	if mode == diff.Base {
		base, err := w.mergeBase(ctx, dir)
		if err != nil {
			return diff.Baseline{}, "", err
		}
		return diff.Baseline{Type: diff.BaselineMergeBase, Commit: base}, base, nil
	}
	head, err := w.referenceTip(ctx, dir, "HEAD")
	if err != nil {
		return diff.Baseline{}, "", err
	}
	if head != "" {
		return diff.Baseline{Type: diff.BaselineHead, Commit: head}, head, nil
	}
	empty, err := w.run(ctx, dir, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return diff.Baseline{}, "", err
	}
	return diff.Baseline{Type: diff.BaselineEmptyTree}, strings.TrimSpace(string(empty)), nil
}

func (w Workspace) mergeBase(ctx context.Context, dir string) (string, error) {
	source, err := w.defaultBranch(ctx, dir)
	if err != nil {
		return "", err
	}
	if source.tip == "" {
		return "", ErrNoBase
	}
	head, err := w.referenceTip(ctx, dir, "HEAD")
	if err != nil {
		return "", err
	}
	if head == "" {
		return "", ErrNoBase
	}
	// Status 1 means the histories have no common ancestor. Invalid objects,
	// process failures, and cancellation retain their distinct error causes.
	out, err := w.runAllowingExitCode(ctx, dir, 1, "merge-base", head, source.tip)
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(string(out))
	if base == "" {
		return "", ErrNoBase
	}
	return base, nil
}

const remoteDefaultRef = "refs/remotes/origin/HEAD"

type defaultBranchSource struct {
	referenceRoots []string
	tip            string
}

// Full refs keep Git's short-name lookup from selecting a shadowing tag or local
// branch.
func (w Workspace) defaultBranch(ctx context.Context, dir string) (defaultBranchSource, error) {
	out, err := w.runAllowingExitCode(ctx, dir, 1, "symbolic-ref", "--quiet", remoteDefaultRef)
	if err != nil {
		return defaultBranchSource{}, err
	}
	source := defaultBranchSource{referenceRoots: []string{remoteDefaultRef}}
	if ref := strings.TrimSpace(string(out)); strings.HasPrefix(ref, "refs/remotes/") {
		source.tip, err = w.referenceTip(ctx, dir, ref)
		return source, err
	}
	for _, ref := range []string{"refs/heads/main", "refs/heads/master"} {
		source.referenceRoots = append(source.referenceRoots, ref)
		source.tip, err = w.referenceTip(ctx, dir, ref)
		if err != nil {
			return defaultBranchSource{}, err
		}
		if source.tip != "" {
			break
		}
	}
	return source, nil
}

func (w Workspace) referenceTip(ctx context.Context, dir, ref string) (string, error) {
	out, err := w.runAllowingExitCode(ctx, dir, 1, "rev-parse", "--verify", "--quiet", ref)
	return strings.TrimSpace(string(out)), err
}
