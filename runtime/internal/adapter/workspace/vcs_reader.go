package workspace

import (
	"context"
	"errors"
	"strings"

	workspaceapp "github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

type VCS struct{ Git git.Workspace }

func (v VCS) Checkout(ctx context.Context, root string) (*workspaceapp.Checkout, error) {
	checkout, err := v.Git.Checkout(ctx, root)
	if err != nil || checkout == nil {
		return nil, vcsError(err)
	}
	id, err := directoryid.Of(checkout.Root)
	if err != nil {
		return nil, err
	}
	return &workspaceapp.Checkout{
		RepositoryID: id, Head: checkout.Head, Branch: strings.TrimPrefix(checkout.Reference, process.BranchRefPrefix),
		Root: checkout.Root, Linked: checkout.Linked(),
	}, nil
}

func (v VCS) Upstream(ctx context.Context, checkout workspaceapp.Checkout) (branch, url string, err error) {
	id, err := directoryid.Of(checkout.Root)
	if err != nil {
		return "", "", err
	}
	if id != checkout.RepositoryID {
		return "", "", workspaceapp.ErrWorkspaceChanged
	}
	upstream, err := v.Git.Upstream(ctx, checkout.Root, process.BranchRefPrefix+checkout.Branch, checkout.Head)
	return upstream.Branch, upstream.URL, vcsError(err)
}

func (v VCS) Compare(ctx context.Context, root, head string, mode diff.Mode, budget diff.Budget) (diff.Result, error) {
	result, err := v.Git.Compare(ctx, root, head, mode, budget)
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
	case errors.Is(err, git.ErrResultTooLarge):
		return errors.Join(workspaceapp.ErrVCSResultTooLarge, err)
	case errors.Is(err, git.ErrPatchEncoding):
		return workspaceapp.ErrWorktreePatchEncoding
	case errors.Is(err, git.ErrUnpatchablePath):
		return errors.Join(workspaceapp.ErrVCSUnpatchablePath, err)
	default:
		return err
	}
}
