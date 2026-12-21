package delivery

import (
	"bytes"
	"context"
	json "encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

const (
	TaskWorktreesCreate  Name = "tasks.create"
	TaskWorktreesList    Name = "tasks.list"
	TaskWorktreesPreview Name = "tasks.previewHandoff"
	TaskWorktreesApply   Name = "tasks.handoff"
	TaskWorktreesRelease Name = "tasks.release"
)

func registerTaskWorktrees(registry *Registry) {
	git := requires(protocol.FeatureGit)
	registry.external(MethodMeta{Name: TaskWorktreesCreate, GoName: "CreateTask", CapabilityRules: git,
		Result: reflect.TypeFor[*protocol.TaskTree](), Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrWorkspaceChanged, protocol.ErrVcsUnavailable,
			protocol.ErrLaunchForbidden, protocol.ErrTaskConflict,
		}}, protocol.ErrEffectUnresolved, (*Handler).replayCreateTask)
	registry.query(MethodMeta{Name: TaskWorktreesList, GoName: "ListTasks", CapabilityRules: git},
		(*Handler).ListTasks)
	registry.query(MethodMeta{Name: TaskWorktreesPreview, GoName: "PreviewTaskHandoff", CapabilityRules: git,
		Errors: []protocol.ProblemKind{protocol.ErrVersionConflict, protocol.ErrNotFound, protocol.ErrTaskNotReady, protocol.ErrWorkspaceChanged, protocol.ErrVcsUnavailable}},
		(*Handler).PreviewTaskHandoff)
	registerWorktreeWrite(registry, MethodMeta{Name: TaskWorktreesApply, GoName: "HandoffTask", CapabilityRules: git,
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrVersionConflict,
			protocol.ErrWorkspaceChanged, protocol.ErrTaskConflict, protocol.ErrTaskNotReady,
		}}, (*Handler).applyWorktreeHandoff)
	registerWorktreeWrite(registry, MethodMeta{Name: TaskWorktreesRelease, GoName: "ReleaseTask", CapabilityRules: git,
		Errors: []protocol.ProblemKind{
			protocol.ErrNotFound, protocol.ErrTaskInUse,
			protocol.ErrWorkspaceChanged,
		}}, (*Handler).releaseTaskWorktree)
}

func registerWorktreeWrite[Params any](registry *Registry, meta MethodMeta,
	prepare func(*Handler, context.Context, Params, operation.ExternalReply[workspace.TaskWorktree]) error) {
	meta.Result = reflect.TypeFor[*protocol.TaskTree]()
	registry.external(meta, protocol.ErrEffectUnresolved, func(owner *Handler, ctx context.Context, in Params, call keyedCall) protocol.OperationResult {
		payload, err := call.replay.InvokeOwnedExternal(ctx, call.key, call.fingerprint, call.admit, call.dispatch, owner.taskWorktrees.Writer(),
			func(complete operation.ExternalCompletion) error {
				return prepare(owner, ctx, in, func(ctx context.Context, value workspace.TaskWorktree, write operation.ExternalExecution) (bool, error) {
					success, err := encodeAtomicResult(call.method, new(presentTask(value)))
					if err != nil {
						return false, err
					}
					receipt, err := complete(ctx, write, success)
					return bytes.Equal(receipt, success), err
				})
			}, EncodeTaskWriteRefusal)
		return call.result(ctx, payload, err)
	})
}

func EncodeTaskWriteRefusal(cause error) ([]byte, error) {
	return encodeAcknowledgement(taskWorktreeError(cause))
}

func EncodeTaskCreationReceipt(task workspace.TaskWorktree) ([]byte, error) {
	method, _ := contract.lookup(TaskWorktreesCreate)
	return encodeAtomicResult(method, new(presentTask(task)))
}

func (e *Endpoint) RecoverExternal(ctx context.Context) error {
	return e.idempotency.RecoverExternal(ctx, e.target.taskWorktrees.Writer(), e.target.registerCreatedTask)
}

func (s *Handler) registerCreatedTask(ctx context.Context, payload []byte) error {
	var outcome storedOutcome
	if err := decodeStoredJSON(payload, &outcome); err != nil {
		return err
	}
	if outcome.Problem != nil {
		return nil
	}
	var task protocol.TaskTree
	if err := decodeStoredJSON(outcome.Value, &task); err != nil {
		return err
	}
	return s.taskWorktrees.Register(ctx, task.ID, task.WorkspaceID)
}

func (s *Handler) replayCreateTask(ctx context.Context, in protocol.CreateTaskRequest, call keyedCall) protocol.OperationResult {
	payload, written, err := call.replay.InvokePlannedExternal(ctx, call.key, call.fingerprint, call.admit, call.dispatch, s.taskWorktrees.Writer(), s.registerCreatedTask,
		func(ctx context.Context) ([]byte, error) {
			source, err := s.workspaceDiscovery.Require(ctx, in.SourceID)
			if err != nil {
				return nil, comparisonError(err)
			}
			plan, err := s.taskWorktrees.PrepareCreate(ctx, source.Path(), in.Base, in.Setup)
			if err != nil {
				return nil, err
			}
			checkout, err := s.checkout(ctx, protocol.WorkspaceRequest{WorkspaceID: in.SourceID})
			if err != nil {
				return nil, err
			}
			if checkout == nil || checkout.Revision != in.Revision {
				return nil, protocol.ErrWorkspaceChanged
			}
			return plan, nil
		}, EncodeTaskWriteRefusal)
	result := call.result(ctx, payload, err)
	if written && result.Failure == nil {
		s.taskWorktrees.PublishCatalogChange()
	}
	return result
}

func (s *Handler) ListTasks(ctx context.Context, in protocol.ListTasksRequest) (*protocol.TreeCatalog, error) {
	size, position, err := s.pageRequest(ctx, in.PageQuery)
	if err != nil {
		return nil, err
	}
	filter := workspace.TaskFilter{SourceID: in.SourceID, WorkspaceID: in.WorkspaceID, TaskID: in.TaskID}
	catalog, err := s.taskWorktrees.List(ctx, filter)
	if err != nil {
		return nil, taskWorktreeError(err)
	}
	sources := make([]protocol.Workspace, 0)
	seen := make(map[string]bool)
	addSource := func(id string) error {
		if id == "" || seen[id] {
			return nil
		}
		page, err := s.ListWorkspaces(ctx, protocol.ListWorkspacesRequest{WorkspaceID: id})
		if err != nil {
			return err
		}
		sources = append(sources, page.Data...)
		seen[id] = true
		return nil
	}
	if err := addSource(in.SourceID); err != nil {
		return nil, err
	}
	for _, id := range catalog.Sources {
		if err := addSource(id); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(sources, func(a, b protocol.Workspace) int {
		if n := strings.Compare(a.Root.HostPath, b.Root.HostPath); n != 0 {
			return n
		}
		return strings.Compare(a.ID, b.ID)
	})
	tasks := catalog.Tasks
	keys := make([]string, len(tasks))
	for i, task := range tasks {
		keys[i] = task.Version + strconv.FormatBool(task.Available)
	}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return nil, err
	}
	page, err := revisionPage(ctx, s, TaskWorktreesList, position, protocol.ContentDigest(encoded), []string{in.SourceID, in.WorkspaceID, in.TaskID}, len(tasks), size, func(i int) protocol.TaskTree { return presentTask(tasks[i]) })
	if err != nil {
		return nil, err
	}
	return &protocol.TreeCatalog{Page: *page, Sources: sources}, nil
}

type handoffIntent struct {
	Key              protocol.TaskKey
	Target           protocol.WorkspaceRequest
	Revision, Digest string
}

func (s *Handler) PreviewTaskHandoff(ctx context.Context, in protocol.TaskKey) (*protocol.Handoff, error) {
	result, err := s.taskWorktrees.Preview(ctx, in.TaskID, in.Version)
	if errors.Is(err, workspace.ErrTaskUnresolved) {
		return nil, protocol.ErrTaskNotReady
	}
	if err != nil {
		return nil, taskWorktreeError(err)
	}
	target := protocol.WorkspaceRequest{WorkspaceID: result.Worktree.SourceID}
	checkout, err := s.checkout(ctx, target)
	if err != nil {
		return nil, err
	}
	if checkout == nil || checkout.Head != result.Head || checkout.Dirty || result.Branch == nil && !checkout.Detached || result.Branch != nil && checkout.Branch != *result.Branch {
		return nil, protocol.ErrWorkspaceChanged
	}
	patch, err := s.publishContent(ctx, "result", "handoff.patch", "text/x-diff", []byte(result.Patch))
	if err != nil {
		return nil, err
	}
	preview, err := s.issuePreview(ctx, TaskWorktreesApply, nil, handoffIntent{Key: in, Target: target, Revision: checkout.Revision, Digest: result.Digest})
	if err != nil {
		return nil, err
	}
	return &protocol.Handoff{Preview: preview, Task: presentTask(result.Worktree), Target: *checkout, Digest: result.Digest, Patch: patch, Conflicts: []string{}}, nil
}

func (s *Handler) applyWorktreeHandoff(ctx context.Context, in protocol.HandoffRequest, complete operation.ExternalReply[workspace.TaskWorktree]) error {
	var intent handoffIntent
	if err := s.inspectPreview(ctx, TaskWorktreesApply, in.Preview, &intent); err != nil {
		return err
	}
	if intent.Digest != in.Digest {
		return protocol.ErrPreviewChanged
	}
	checkout, err := s.checkout(ctx, intent.Target)
	if errors.Is(err, protocol.ErrVcsUnavailable) {
		return protocol.ErrWorkspaceChanged
	}
	if err != nil {
		return err
	}
	if checkout == nil || checkout.Revision != intent.Revision {
		return protocol.ErrWorkspaceChanged
	}
	return s.taskWorktrees.ApplyHandoff(ctx, intent.Key.TaskID, intent.Key.Version, in.Digest, complete)
}

func (s *Handler) releaseTaskWorktree(ctx context.Context, in protocol.TaskKey, complete operation.ExternalReply[workspace.TaskWorktree]) error {
	return s.taskWorktrees.Release(ctx, in.TaskID, in.Version, complete)
}

var taskStates = wireVocabulary[workspace.TaskState, protocol.TreeState]{
	{workspace.Preparing, protocol.TreePreparing}, {workspace.Ready, protocol.TreeReady}, {workspace.HandingOff, protocol.TreeHandingOff}, {workspace.Releasing, protocol.TreeReleasing}, {workspace.Released, protocol.TreeReleased}, {workspace.Failed, protocol.TreeFailed}, {workspace.NeedsReconciliation, protocol.TreeNeedsReconciliation},
}

func presentTask(task workspace.TaskWorktree) protocol.TaskTree {
	out := protocol.TaskTree{ID: task.ID, Version: task.Version, SourceID: task.SourceID, WorkspaceID: task.WorkspaceID, BaseCommit: task.Base, State: taskStates.mustWire(task.State), Available: task.Available}
	effect := protocol.Effect{ID: task.Version, Kind: "worktree", State: protocol.EffectConfirmed, UpdatedAt: task.At}
	switch task.State {
	case workspace.Preparing, workspace.HandingOff, workspace.Releasing:
		effect.State = protocol.EffectDispatched
	case workspace.Failed:
		effect.State = protocol.EffectFailed
	case workspace.NeedsReconciliation:
		effect.State = protocol.EffectUnknown
		out.Problem = new(protocol.NewFailure(protocol.ErrEffectUnresolved, "the last checkout operation is unconfirmed").Problem())
	}
	out.Effects = []protocol.Effect{effect}
	if setup := task.Setup; setup != nil {
		out.Setup = &protocol.Setup{Command: setup.Command, ExitCode: setup.ExitCode}
		if setup.Output != "" {
			out.Setup.Output = []protocol.Block{{Kind: protocol.BlockText, Text: strings.ToValidUTF8(setup.Output, "�")}}
		}
		if setup.Failure != "" {
			out.Setup.Problem = &protocol.FailureData{Code: "setup_failed", Message: setup.Failure, Recovery: protocol.RecoverReview}
		}
	}
	return out
}

func taskWorktreeError(err error) error {
	switch {
	case errors.Is(err, workspace.ErrTaskWorktreeNotFound):
		return protocol.ErrNotFound
	case errors.Is(err, workspace.ErrTaskVersionConflict):
		return protocol.ErrVersionConflict
	case errors.Is(err, workspace.ErrTaskNotReady):
		return protocol.ErrTaskNotReady
	case errors.Is(err, workspace.ErrTaskWorktreeBusy):
		return protocol.ErrTaskInUse
	case errors.Is(err, workspace.ErrTaskWorktreeChanged):
		return protocol.ErrWorkspaceChanged
	case errors.Is(err, workspace.ErrTaskConflict):
		return protocol.ErrTaskConflict
	case errors.Is(err, workspace.ErrTaskUnresolved):
		return protocol.ErrEffectUnresolved
	case errors.Is(err, workspace.ErrSetupForbidden):
		return protocol.ErrLaunchForbidden
	case errors.Is(err, workspace.ErrTaskWorktreeInput), errors.Is(err, workspace.ErrWorktreePatchEncoding):
		return protocol.NewFailure(protocol.ErrInvalidParams, err.Error(), err)
	default:
		return comparisonError(err)
	}
}
