package workspace

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/samber/lo"
)

const (
	maxWorkspaceDiffFiles = 10_000
	maxWorkspaceDiffRows  = 1_000_000
	maxWorkspaceDiffBytes = 64 << 20
)

type VCS struct {
	scope *Scope
	git   gitReader
}

func NewVCS(scope *Scope, git gitReader) (*VCS, error) {
	if scope == nil {
		return nil, errors.New("workspace: vcs scope is required")
	}
	if lo.IsNil(git) {
		return nil, errors.New("workspace: git reader is required")
	}
	return &VCS{scope: scope, git: git}, nil
}

type gitReader interface {
	Checkout(context.Context, string) (*Checkout, error)
	Upstream(context.Context, Checkout) (branch, url string, err error)
	Compare(context.Context, string, diff.Mode, diff.Budget) (diff.Result, error)
}
type Checkout struct {
	RepositoryID string
	Head         string
	Branch       string
	Root         string
	Linked       bool
}

type Comparison struct {
	Checkout
	diff.Result
}

var ErrWorkspaceChanged = errors.New("workspace: comparison sources changed")

func (v *VCS) Upstream(ctx context.Context, checkout Checkout) (branch, url string, err error) {
	if checkout.Branch == "" || checkout.Head == "" {
		return "", "", nil
	}
	root, err := v.scope.ResolveRoot(checkout.Root)
	if err != nil {
		return "", "", err
	}
	if root != checkout.Root {
		return "", "", ErrWorkspaceChanged
	}
	return v.git.Upstream(ctx, checkout)
}

func (v *VCS) Compare(ctx context.Context, cwd string, mode diff.Mode) (*Comparison, error) {
	root, err := v.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	checkout, err := v.git.Checkout(ctx, root)
	if err != nil || checkout == nil {
		return nil, err
	}
	result, err := v.git.Compare(ctx, root, mode, diff.Budget{Files: maxWorkspaceDiffFiles, Rows: maxWorkspaceDiffRows, Bytes: maxWorkspaceDiffBytes})
	if err != nil {
		return nil, err
	}
	current, err := v.git.Checkout(ctx, root)
	if err != nil {
		return nil, err
	}
	if current == nil || *current != *checkout || mode != diff.Base && result.Baseline.Commit != checkout.Head {
		return nil, ErrWorkspaceChanged
	}
	return &Comparison{Checkout: *checkout, Result: result}, nil
}
