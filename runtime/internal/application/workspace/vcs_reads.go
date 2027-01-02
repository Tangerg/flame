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
	discovery *Discovery
	git       gitReader
}

func NewVCS(discovery *Discovery, git gitReader) (*VCS, error) {
	if discovery == nil {
		return nil, errors.New("workspace: vcs discovery is required")
	}
	if lo.IsNil(git) {
		return nil, errors.New("workspace: git reader is required")
	}
	return &VCS{discovery: discovery, git: git}, nil
}

type gitReader interface {
	Checkout(context.Context, string) (*Checkout, error)
	Revision(ctx context.Context, dir string, checkout Checkout) (*Revision, error)
	Status(ctx context.Context, dir string, checkout Checkout) (*Status, error)
	Compare(ctx context.Context, dir, head string, mode diff.Mode, budget diff.Budget) (diff.Result, error)
}

type Checkout struct {
	RepositoryID string
	Head         string
	Branch       string
	Linked       bool
}

type Revision struct {
	Checkout
	diff.Revision
}

type Status struct {
	Checkout
	diff.WorktreeStatus
	UpstreamBranch, UpstreamURL string
}

type Comparison struct {
	Checkout
	diff.Result
}

var ErrChanged = errors.New("workspace: comparison sources changed")

func (v *VCS) Revision(ctx context.Context, workspaceID string) (*Revision, error) {
	return v.observe(ctx, workspaceID, v.git.Revision)
}

func (v *VCS) Status(ctx context.Context, workspaceID string) (*Status, error) {
	return v.observe(ctx, workspaceID, v.git.Status)
}

func (v *VCS) Compare(ctx context.Context, workspaceID string, mode diff.Mode) (*Comparison, error) {
	return v.observe(ctx, workspaceID, func(ctx context.Context, dir string, checkout Checkout) (*Comparison, error) {
		result, err := v.git.Compare(ctx, dir, checkout.Head, mode, diff.Budget{Files: maxWorkspaceDiffFiles, Rows: maxWorkspaceDiffRows, Bytes: maxWorkspaceDiffBytes})
		return &Comparison{Checkout: checkout, Result: result}, err
	})
}

// The directory and its checkout must both still match when the read ends.
// The selected directory can be a subdirectory of the checkout.
func (v *VCS) observe[T any](ctx context.Context, workspaceID string, read func(context.Context, string, Checkout) (*T, error)) (*T, error) {
	location, err := v.discovery.Require(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	dir := location.Path()
	checkout, err := v.git.Checkout(ctx, dir)
	if err != nil || checkout == nil {
		return nil, err
	}
	result, err := read(ctx, dir, *checkout)
	if err != nil {
		return nil, err
	}
	current, err := v.git.Checkout(ctx, dir)
	if err != nil {
		return nil, err
	}
	if current == nil || *current != *checkout {
		return nil, ErrChanged
	}
	if _, err := v.discovery.Require(ctx, workspaceID); err != nil {
		return nil, ErrChanged
	}
	return result, nil
}
