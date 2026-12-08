package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/domain/diff"
	"github.com/samber/lo"
)

const (
	maxWorkspaceChanges   = 10_000
	maxWorkspaceDiffFiles = 5_000
	maxWorkspaceDiffRows  = 5_000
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
	Checkout(ctx context.Context, root string) (*Checkout, error)
	Changes(ctx context.Context, root string, maxChanges int) ([]diff.Change, error)
	Diff(ctx context.Context, root, path string, mode diff.Mode, format diff.Format, budget diff.Budget) (diff.Result, error)
}

type Checkout struct {
	Root           string
	Head           string
	Branch         string
	UpstreamBranch string
	UpstreamURL    string
	Linked         bool
}

func (v *VCS) Checkout(ctx context.Context, cwd string) (*Checkout, error) {
	root, err := v.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	return v.git.Checkout(ctx, root)
}

type DiffInput struct {
	CWD      string
	Path     string
	Mode     diff.Mode
	Format   diff.Format
	RowLimit *int
}

func (v *VCS) Changes(ctx context.Context, cwd string) ([]diff.Change, error) {
	root, err := v.scope.ResolveRoot(cwd)
	if err != nil {
		return nil, err
	}
	return v.git.Changes(ctx, root, maxWorkspaceChanges)
}

func (v *VCS) Diff(ctx context.Context, input DiffInput) (diff.Result, error) {
	mode := input.Mode
	if mode == "" {
		mode = diff.Worktree
	}
	format := input.Format
	if format == "" {
		format = diff.Rows
	}
	budget := diff.Budget{Files: maxWorkspaceDiffFiles, Rows: maxWorkspaceDiffRows, Bytes: maxWorkspaceDiffBytes}
	if limit := input.RowLimit; limit != nil {
		if format == diff.Raw {
			return diff.Result{}, fmt.Errorf("%w: limit is only valid for rows or visual format", ErrPageLimit)
		}
		if *limit <= 0 {
			return diff.Result{}, ErrPageLimit
		}
		budget.Rows = min(*limit, budget.Rows)
	}
	root, err := v.scope.ResolveRoot(input.CWD)
	if err != nil {
		return diff.Result{}, err
	}
	path := ""
	if input.Path != "" {
		path, err = v.scope.paths.ResolveInRoot(root, input.Path)
		if err != nil {
			return diff.Result{}, err
		}
	}
	return v.git.Diff(ctx, root, path, mode, format, budget)
}
