package pluginservices

import (
	"context"
	"errors"
	"fmt"

	backendadapter "github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	"github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// ToolResults asks the plugin that offered a Tool how a call to it ended.
type ToolResults struct{ backends *backendadapter.Backends }

func NewToolResults(backends *backendadapter.Backends) (*ToolResults, error) {
	if backends == nil {
		return nil, errors.New("tool results: backends are required")
	}
	return &ToolResults{backends: backends}, nil
}

func (r *ToolResults) OriginalToolResult(ctx context.Context, called tool.Identity, callID string, arguments tool.Arguments) (_ *pluginsdk.ToolResult, err error) {
	lease, err := r.borrowSource(ctx, called)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	admitted, err := framevalue.ParseJSON([]byte(arguments.Canonical()))
	if err != nil {
		return nil, err
	}
	ctx = operation.Bind(ctx, "plugins.tool-receipt", callID)
	invocation, err := operation.Capture(ctx, plugin.InstallationTarget(lease.Actor().InstallationID()))
	if err != nil {
		return nil, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return nil, err
	}
	var result *pluginsdk.ToolResult
	err = lease.Query(ctx, backend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		result, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, called.Ref.Name(), admitted)
		return err
	})
	return result, err
}

// ReachOriginalToolSource fails while the source that took a call cannot answer
// for it.
func (r *ToolResults) ReachOriginalToolSource(ctx context.Context, called tool.Identity) error {
	lease, err := r.borrowSource(ctx, called)
	if err != nil {
		return err
	}
	return lease.Close()
}

func (r *ToolResults) borrowSource(ctx context.Context, called tool.Identity) (*backendadapter.Lease, error) {
	release, installed := plugin.ToolRelease(called)
	if !installed {
		return nil, fmt.Errorf("%w: %s belongs to no plugin", plugin.ErrInvalid, called.Ref)
	}
	return r.backends.BorrowRelease(ctx, release)
}
