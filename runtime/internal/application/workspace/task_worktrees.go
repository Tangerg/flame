package workspace

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
)

var (
	ErrTaskWorktreeNotFound  = errors.New("workspace: task worktree is not registered")
	ErrTaskWorktreeBusy      = errors.New("workspace: a task or its destination is in use")
	ErrTaskWorktreeChanged   = errors.New("workspace: the worktree or destination changed")
	ErrTaskWorktreeInput     = errors.New("workspace: a valid commit or branch is required")
	ErrTaskWorktreeScope     = errors.New("workspace: invalid task worktree catalog scope")
	ErrWorktreePatchEncoding = errors.New("workspace: worktree patch contains invalid UTF-8 bytes")
)

const (
	maxTaskBaseBytes  = 256
	maxTaskSetupBytes = 4096
)

type TaskWorktree struct {
	ID        string
	Path      string
	Source    string
	Base      string
	Setup     *TaskWorktreeSetup
	Available bool
}

type TaskWorktreeSetup struct {
	Command  string
	ExitCode *int
	Output   string
}

type TaskWorktreeCatalogScope struct {
	Workspace *string
	Source    *string
}

type TaskWorktreeCatalog struct {
	Tasks   []TaskWorktree
	Sources []string
	Source  string
}

type WorktreeHandoff struct {
	Worktree TaskWorktree
	Branch   *string
	Head     string
	Digest   string
	Patch    string
}

type taskWorktreeBackend interface {
	operation.ExternalWriter
	PrepareCreate(context.Context, string, string, string) ([]byte, error)
	List(context.Context, TaskWorktreeCatalogScope) (TaskWorktreeCatalog, error)
	CheckoutPath(string) (string, error)
	OpenCheckout(string) (TaskCheckout, error)
	PreviewFork(context.Context, string, string) (WorktreeFork, error)
	RequireVacantCheckout(string) error
}

// The checkout admission must stay live from opening through an admitted write.
type TaskCheckout interface {
	SourcePath() string
	Inspect(context.Context) (TaskWorktree, error)
	PreviewHandoff(context.Context) (WorktreeHandoff, error)
	PrepareHandoff(context.Context, string) (WorktreeHandoff, operation.ExternalExecution, error)
	PrepareRelease(context.Context) (operation.ExternalExecution, error)
}

type worktreeMutationGate interface {
	AcquireWorkingTreeMutation(string) (func(), bool, error)
	AcquireWorkingTreeRemoval(string) (func(), bool, error)
}

type boundWorkspaceReader interface {
	BoundWorkspacePaths(context.Context) ([]string, error)
}

type TaskWorktrees struct {
	scope         *Scope
	backend       taskWorktreeBackend
	gate          worktreeMutationGate
	sessions      boundWorkspaceReader
	forkPending   func(context.Context, string) (bool, error)
	invalidations invalidation.Publish
}

func NewTaskWorktrees(scope *Scope, backend taskWorktreeBackend, gate worktreeMutationGate, sessions boundWorkspaceReader, forkPending func(context.Context, string) (bool, error), invalidations invalidation.Publish) *TaskWorktrees {
	return &TaskWorktrees{scope: scope, backend: backend, gate: gate, sessions: sessions, forkPending: forkPending, invalidations: invalidations}
}

func (w *TaskWorktrees) PrepareCreate(ctx context.Context, source, base, setup string) ([]byte, error) {
	if strings.TrimSpace(base) != base || base == "" || len(base) > maxTaskBaseBytes || len(setup) > maxTaskSetupBytes {
		return nil, ErrTaskWorktreeInput
	}
	path, err := w.scope.ResolveRoot(source)
	if err != nil {
		return nil, err
	}
	return w.backend.PrepareCreate(ctx, path, base, setup)
}

func (w *TaskWorktrees) List(ctx context.Context, scope TaskWorktreeCatalogScope) (TaskWorktreeCatalog, error) {
	if scope.Workspace != nil {
		if scope.Source != nil || *scope.Workspace == "" {
			return TaskWorktreeCatalog{}, fmt.Errorf("%w: select one workspace or source", ErrTaskWorktreeScope)
		}
		root, err := w.scope.ResolveRoot(*scope.Workspace)
		if err != nil {
			return TaskWorktreeCatalog{}, err
		}
		scope.Workspace = &root
	}
	if scope.Source != nil && !filepath.IsAbs(*scope.Source) {
		return TaskWorktreeCatalog{}, fmt.Errorf("%w: source must be an absolute path", ErrTaskWorktreeScope)
	}
	return w.backend.List(ctx, scope)
}

func (w *TaskWorktrees) Preview(ctx context.Context, id string) (WorktreeHandoff, error) {
	task, err := w.backend.OpenCheckout(id)
	if err != nil {
		return WorktreeHandoff{}, err
	}
	return task.PreviewHandoff(ctx)
}

func (w *TaskWorktrees) Writer() operation.ExternalWriter { return w.backend }

func (w *TaskWorktrees) ApplyHandoff(ctx context.Context, id, digest string, complete operation.ExternalReply[WorktreeHandoff]) error {
	path, err := w.backend.CheckoutPath(id)
	if err != nil {
		return err
	}
	release, err := w.claim(path)
	if err != nil {
		return err
	}
	defer release()
	task, err := w.backend.OpenCheckout(id)
	if err != nil {
		return err
	}
	releaseSource, err := w.claim(task.SourcePath())
	if err != nil {
		return err
	}
	defer releaseSource()
	result, apply, err := task.PrepareHandoff(ctx, digest)
	if err != nil {
		return err
	}
	_, err = complete(ctx, result, apply)
	return err
}

func (w *TaskWorktrees) Release(ctx context.Context, id string, complete operation.ExternalReply[struct{}]) error {
	path, err := w.backend.CheckoutPath(id)
	if err != nil {
		return err
	}
	release, ok, err := w.gate.AcquireWorkingTreeRemoval(path)
	if err != nil {
		return err
	}
	if !ok {
		return ErrTaskWorktreeBusy
	}
	defer release()
	pending, err := w.forkPending(ctx, id)
	if err != nil {
		return err
	}
	if pending {
		return ErrTaskWorktreeBusy
	}
	task, err := w.backend.OpenCheckout(id)
	if err != nil {
		return err
	}
	paths, err := w.sessions.BoundWorkspacePaths(ctx)
	if err != nil {
		return err
	}
	for _, address := range paths {
		affected, err := w.scope.paths.RemovalAffectsDirectory(path, address)
		if err != nil {
			return err
		}
		if affected {
			return ErrTaskWorktreeBusy
		}
	}
	remove, err := task.PrepareRelease(ctx)
	if err != nil {
		return err
	}
	applied, err := complete(ctx, struct{}{}, remove)
	if applied {
		w.PublishCatalogChange()
	}
	return err
}

func (w *TaskWorktrees) PublishCatalogChange() {
	w.invalidations.Notify(invalidation.Notice{Resource: invalidation.TaskWorktrees})
}

func (w *TaskWorktrees) claim(path string) (func(), error) {
	release, ok, err := w.gate.AcquireWorkingTreeMutation(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrTaskWorktreeBusy
	}
	return release, nil
}
