package workspace

import (
	"context"
	"errors"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

type VCS struct{ Git git.Workspace }

func (v VCS) Checkout(ctx context.Context, root string) (*workspaceapp.Checkout, error) {
	checkout, err := v.Git.Checkout(ctx, root)
	if err != nil || checkout == nil {
		return nil, vcsError(err)
	}
	return &workspaceapp.Checkout{
		Root: checkout.Root, Head: checkout.Head, Branch: strings.TrimPrefix(checkout.Reference, process.BranchRefPrefix),
		UpstreamBranch: checkout.UpstreamBranch, UpstreamURL: checkout.UpstreamURL, Linked: checkout.Linked(),
	}, nil
}

func (v VCS) Changes(ctx context.Context, root string, maxChanges int) ([]diff.Change, error) {
	changes, err := v.Git.Changes(ctx, root, maxChanges)
	return changes, vcsError(err)
}

func (v VCS) Diff(ctx context.Context, root, path string, mode diff.Mode, format diff.Format, budget diff.Budget) (diff.Result, error) {
	result, err := v.Git.Diff(ctx, root, path, mode, format, budget)
	return result, vcsError(err)
}

func vcsError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, git.ErrNotRepo), errors.Is(err, git.ErrUnavailable):
		return errors.Join(workspaceapp.ErrVCSUnavailable, err)
	case errors.Is(err, git.ErrNoBase):
		return errors.Join(workspaceapp.ErrVCSBaseUnknown, err)
	case errors.Is(err, git.ErrNonUTF8Patch):
		return errors.Join(workspaceapp.ErrUnsupportedFile, err)
	case errors.Is(err, git.ErrResultTooLarge):
		return errors.Join(workspaceapp.ErrVCSResultTooLarge, err)
	case errors.Is(err, git.ErrUnpatchablePath):
		return errors.Join(workspaceapp.ErrVCSUnpatchablePath, err)
	default:
		return err
	}
}
