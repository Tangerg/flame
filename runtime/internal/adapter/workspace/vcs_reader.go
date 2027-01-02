package workspace

import (
	"context"
	"errors"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/runtime/internal/infra/git"
	"github.com/Tangerg/flame/runtime/internal/infra/git/process"
)

type VCS struct{ Git git.Workspace }

func (v VCS) Checkout(ctx context.Context, root string) (*workspace.Checkout, error) {
	checkout, err := v.Git.Checkout(ctx, root)
	if err != nil || checkout == nil {
		return nil, vcsError(err)
	}
	id, err := directoryid.Of(checkout.Root)
	if err != nil {
		return nil, err
	}
	return &workspace.Checkout{
		RepositoryID: id, Head: checkout.Head, Branch: strings.TrimPrefix(checkout.Reference, process.BranchRefPrefix),
		Linked: checkout.Linked(),
	}, nil
}

func (v VCS) Revision(ctx context.Context, dir string, checkout workspace.Checkout) (*workspace.Revision, error) {
	local, err := v.Git.Revision(ctx, dir, checkout.Head)
	return &workspace.Revision{Checkout: checkout, Revision: local}, vcsError(err)
}

func (v VCS) Status(ctx context.Context, dir string, checkout workspace.Checkout) (*workspace.Status, error) {
	local, err := v.Git.Status(ctx, dir, checkout.Head)
	if err != nil {
		return nil, vcsError(err)
	}
	status := &workspace.Status{Checkout: checkout, WorktreeStatus: local}
	if checkout.Branch != "" && checkout.Head != "" {
		upstream, err := v.Git.Upstream(ctx, dir, process.BranchRefPrefix+checkout.Branch, checkout.Head)
		if err != nil {
			return nil, vcsError(err)
		}
		status.UpstreamBranch, status.UpstreamURL = upstream.Branch, upstream.URL
	}
	return status, nil
}

func (v VCS) Compare(ctx context.Context, dir, head string, mode diff.Mode, budget diff.Budget) (diff.Result, error) {
	result, err := v.Git.Compare(ctx, dir, head, mode, budget)
	return result, vcsError(err)
}

func vcsError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, git.ErrNotRepo), errors.Is(err, git.ErrUnavailable):
		return errors.Join(workspace.ErrVCSUnavailable, err)
	case errors.Is(err, git.ErrNoBase):
		return errors.Join(workspace.ErrVCSBaseUnknown, err)
	case errors.Is(err, git.ErrResultTooLarge):
		return errors.Join(workspace.ErrVCSResultTooLarge, err)
	case errors.Is(err, git.ErrPatchEncoding):
		return workspace.ErrWorktreePatchEncoding
	case errors.Is(err, git.ErrUnpatchablePath):
		return errors.Join(workspace.ErrVCSUnpatchablePath, err)
	default:
		return err
	}
}
