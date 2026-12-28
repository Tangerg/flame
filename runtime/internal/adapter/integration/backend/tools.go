package backend

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/Tangerg/flame/runtime/internal/adapter/executionctx"
	"github.com/Tangerg/flame/runtime/internal/application/agent/runs"
	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	domaintool "github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/runtime/internal/infra/filesystem/directoryid"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Tool is one model Tool that a plugin listed. It keeps the release that did,
// including across model aliases.
type Tool struct {
	definition toolcontract.Definition
	identity   domaintool.Identity
	title      string
	summary    string
	backends   *Backends
}

func (t Tool) Definition() toolcontract.Definition { return t.definition }
func (t Tool) ToolIdentity() domaintool.Identity   { return t.identity }
func (t Tool) SourceTitle() string                 { return t.title }
func (t Tool) SourceSummary() string               { return t.summary }

// Call refuses a call whose plugin changed after the model saw the Tool.
func (t Tool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	release, _ := plugin.ToolRelease(t.identity)
	lease, err := t.backends.BorrowRelease(ctx, release)
	if plugin.Withdrawn(err) || errors.Is(err, plugin.ErrStale) {
		return toolcontract.Result{}, rejected(err)
	}
	if err != nil {
		return toolcontract.Result{}, err
	}
	defer lease.Release(ctx)
	if !slices.ContainsFunc(lease.tools, t.same) {
		return toolcontract.Result{}, rejected(fmt.Errorf("%s no longer offers this tool", lease.Title()))
	}
	return lease.callTool(ctx, t, invocation)
}

func (t Tool) same(other Tool) bool {
	return t.identity == other.identity && domaintool.SameDefinition(t.definition, other.definition)
}

func (l *Lease) callTool(ctx context.Context, listed Tool, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	installation := l.actor.InstallationID()
	captured, err := operation.Capture(ctx, plugin.InstallationTarget(installation))
	if err != nil {
		return toolcontract.Result{}, err
	}
	ctx, err = framecall.WithInvocation(ctx, captured)
	if err != nil {
		return toolcontract.Result{}, err
	}
	execution, err := Execution(executionctx.Scope(ctx))
	if err != nil {
		return toolcontract.Result{}, rejected(err)
	}
	defer l.backends.config.Publish.Notify(invalidation.Notice{Resource: invalidation.PluginData, Source: extension.ContributionSource{InstallationID: installation.String(), Release: l.release.Digest().String()}})
	result, err := l.sendToolCall(ctx, captured.ID, listed.definition.Effect, pluginsdk.ToolCall{Name: listed.definition.Name, Arguments: []byte(invocation.Arguments()), Execution: execution})
	if err != nil {
		return toolcontract.Result{}, err
	}
	return result.ToolOutcome()
}

// Execution admits the paths a plugin may use after its backend is ready.
func Execution(scope runs.ExecutionScope) (pluginsdk.Execution, error) {
	if err := directoryid.Verify(scope.Workspace); err != nil {
		return pluginsdk.Execution{}, err
	}
	if !scope.IsolatedCopy.Empty() {
		if err := directoryid.Verify(scope.IsolatedCopy); err != nil {
			return pluginsdk.Execution{}, err
		}
	}
	return pluginsdk.Execution{
		SessionID: scope.SessionID.String(), Project: scope.Project.String(),
		CWD: scope.Directory().Path(), Workspace: scope.Workspace.Path(),
	}, nil
}

var errToolInterrupted = fmt.Errorf("%w: the call was interrupted and may have taken effect", frame.ErrOutcomeUnknown)

func (l *Lease) sendToolCall(ctx context.Context, callID string, effect toolcontract.Effect, call pluginsdk.ToolCall) (pluginsdk.ToolResult, error) {
	var result pluginsdk.ToolResult
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return result, err
	}
	command, err := pluginsdk.ToolCallCommandID(callID)
	if err != nil {
		return result, err
	}
	admitted, err := framevalue.ParseJSON(call.Arguments)
	if err != nil {
		return result, err
	}
	if effect == toolcontract.EffectSafe {
		err := l.Call(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
			var err error
			result, err = methods.Call.Command(ctx, tools, command, call)
			return err
		})
		return result, queryError(ctx, call.Name, err)
	}
	ended, err := settle(ctx, l, sdkbackend.ToolsExport,
		func(ctx context.Context, tools frame.Service) (*pluginsdk.ToolResult, error) {
			result, err := methods.Call.Command(ctx, tools, command, call)
			return &result, err
		},
		func(ctx context.Context, lease *Lease) (ended *pluginsdk.ToolResult, _ error) {
			err := lease.read(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
				var err error
				ended, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, call.Name, admitted)
				return err
			})
			return ended, err
		})
	switch {
	case err != nil:
		return result, err
	case ended == nil:
		return result, errToolInterrupted
	default:
		return *ended, nil
	}
}

func (l *Lease) listTools(ctx context.Context) ([]Tool, error) {
	methods, err := pluginsdk.NewToolMethods()
	if err != nil {
		return nil, err
	}
	installation := l.actor.InstallationID()
	ctx = operation.Bind(ctx, "plugins.tools", "")
	invocation, err := operation.Capture(ctx, plugin.InstallationTarget(installation))
	if err != nil {
		return nil, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return nil, err
	}
	var catalog pluginsdk.ToolCatalog
	err = l.Query(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		catalog, err = methods.List.Query(ctx, tools, struct{}{})
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := domaintool.ValidateCount(len(catalog.Tools)); err != nil {
		return nil, err
	}
	release := plugin.Dependency{InstallationID: installation, Digest: l.release.Digest()}
	result := make([]Tool, 0, len(catalog.Tools))
	for _, definition := range catalog.Tools {
		if err := domaintool.ValidateDefinition(definition); err != nil {
			return nil, err
		}
		offered, err := plugin.OfferedTool(release, definition.Name)
		if err != nil {
			return nil, err
		}
		result = append(result, Tool{definition: definition, identity: offered, title: l.Title(), summary: catalog.Summary, backends: l.backends})
	}
	return result, nil
}

// ReleaseTools lists the Tools of a plugin while it runs this release.
func (b *Backends) ReleaseTools(ctx context.Context, release plugin.Dependency) ([]Tool, error) {
	live, err := b.await(ctx, release.InstallationID)
	if plugin.Withdrawn(err) {
		return nil, fmt.Errorf("%w: %w", plugin.ErrStale, err)
	}
	if err != nil {
		return nil, err
	}
	if live.release.Digest() != release.Digest {
		return nil, errOtherRelease
	}
	return live.tools, nil
}

func rejected(reason error) error {
	return toolcontract.FailureFromCause(toolcontract.FailureKindRejected, reason)
}
