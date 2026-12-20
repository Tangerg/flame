package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/session"
)

var (
	ErrTaskWorktreeNotFound  = errors.New("workspace: task worktree is not registered")
	ErrTaskVersionConflict   = errors.New("workspace: the task version changed")
	ErrTaskNotReady          = errors.New("workspace: the task is not ready for handoff")
	ErrTaskWorktreeBusy      = errors.New("workspace: a task or its destination is in use")
	ErrTaskWorktreeChanged   = errors.New("workspace: the worktree or destination changed")
	ErrTaskWorktreeInput     = errors.New("workspace: a valid commit or branch is required")
	ErrTaskUnresolved        = errors.New("workspace: cannot confirm last worktree operation")
	ErrTaskConflict          = errors.New("workspace: task or handoff conflicts with the destination")
	ErrSetupForbidden        = errors.New("workspace: setup requires an authorized local command")
	ErrWorktreePatchEncoding = errors.New("workspace: worktree patch contains invalid UTF-8 bytes")
)

const (
	maxTaskBaseBytes  = 256
	maxTaskSetupBytes = 4096
)

type TaskState uint8

const (
	Preparing TaskState = iota + 1
	Ready
	HandingOff
	Releasing
	Released
	Failed
	NeedsReconciliation
)

type TaskTransition struct {
	State   TaskState
	Version string
	At      time.Time
}

func Transition(state TaskState) TaskTransition {
	return TaskTransition{State: state, Version: rand.Text(), At: time.Now().UTC()}
}

type TaskWorktree struct {
	TaskTransition
	SourceID, WorkspaceID string
	ID                    string
	Base                  string
	Setup                 *TaskWorktreeSetup
	Available             bool
}

type TaskWorktreeSetup struct {
	Command  string
	ExitCode *int
	Output   string
	Failure  string
}

type TaskCatalog struct {
	Tasks   []TaskWorktree
	Sources []string
}
type TaskFilter struct{ SourceID, WorkspaceID, TaskID string }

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
	List(context.Context, TaskFilter) (TaskCatalog, error)
	Classify(string, string) (TaskState, error)
	CheckoutPath(string) (string, error)
	OpenCheckout(string) (TaskCheckout, error)
	PreviewFork(context.Context, string, string) (WorktreeFork, error)
	RequireVacantCheckout(string) error
}

// The checkout admission must stay live from opening through an admitted write.
type TaskCheckout interface {
	SourcePath() string
	RequireReady(string) error
	PreviewHandoff(context.Context) (WorktreeHandoff, error)
	PrepareHandoff(context.Context, string) (TaskWorktree, operation.ExternalExecution, error)
	PrepareRelease(context.Context) (TaskWorktree, operation.ExternalExecution, error)
}

type worktreeMutationGate interface {
	AcquireWorkingTreeMutation(string) (func(), bool, error)
	AcquireWorkingTreeRemoval(string) (func(), bool, error)
}

type boundWorkspaceReader interface {
	BoundWorkspacePaths(context.Context) ([]string, error)
	RegisterWorkspace(context.Context, session.Workspace) error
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
	if setup != "" {
		if _, managed := operation.ActorFrom(ctx); managed {
			return nil, ErrSetupForbidden
		}
	}
	path, err := w.scope.ResolveRoot(source)
	if err != nil {
		return nil, err
	}
	return w.backend.PrepareCreate(ctx, path, base, setup)
}

func (w *TaskWorktrees) List(ctx context.Context, filter TaskFilter) (TaskCatalog, error) {
	catalog, err := w.backend.List(ctx, filter)
	if err != nil {
		return TaskCatalog{}, err
	}
	for _, task := range catalog.Tasks {
		if task.Available {
			if err := w.Register(ctx, task.ID, task.WorkspaceID); err != nil {
				return TaskCatalog{}, err
			}
		}
	}
	return catalog, nil
}

// The external writer owns checkout identity. The address book allows the
// normal workspace authorizer to revalidate it on every future use.
func (w *TaskWorktrees) Register(ctx context.Context, id, workspaceID string) error {
	path, err := w.backend.CheckoutPath(id)
	if err != nil {
		return err
	}
	bound, err := session.NewWorkspace(workspaceID, path)
	if err != nil {
		return err
	}
	return w.sessions.RegisterWorkspace(ctx, bound)
}

func (w *TaskWorktrees) Classify(location session.Workspace) (TaskState, error) {
	return w.backend.Classify(location.ID(), location.Path())
}

func (w *TaskWorktrees) Preview(ctx context.Context, id, version string) (WorktreeHandoff, error) {
	task, err := w.backend.OpenCheckout(id)
	if err != nil {
		return WorktreeHandoff{}, err
	}
	if err := task.RequireReady(version); err != nil {
		return WorktreeHandoff{}, err
	}
	return task.PreviewHandoff(ctx)
}

func (w *TaskWorktrees) Writer() operation.ExternalWriter { return w.backend }

func (w *TaskWorktrees) ApplyHandoff(ctx context.Context, id, version, digest string, complete operation.ExternalReply[TaskWorktree]) error {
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
	if err := task.RequireReady(version); err != nil {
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
	applied, err := complete(ctx, result, apply)
	if applied {
		w.PublishCatalogChange()
	}
	return err
}

func (w *TaskWorktrees) Release(ctx context.Context, id, version string, complete operation.ExternalReply[TaskWorktree]) error {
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
	if err := task.RequireReady(version); err != nil {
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
	result, remove, err := task.PrepareRelease(ctx)
	if err != nil {
		return err
	}
	applied, err := complete(ctx, result, remove)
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
		return nil, ErrTaskNotReady
	}
	return release, nil
}
