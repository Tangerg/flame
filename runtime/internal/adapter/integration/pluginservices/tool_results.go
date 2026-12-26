package pluginservices

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// ToolResults asks the plugin that offered a Tool how a call to it ended.
type ToolResults struct{ backends *backend.Backends }

func NewToolResults(backends *backend.Backends) (*ToolResults, error) {
	if backends == nil {
		return nil, errors.New("tool results: backends are required")
	}
	return &ToolResults{backends: backends}, nil
}

func (s *ToolResults) OriginalToolResult(ctx context.Context, called tool.Identity, callID string, arguments tool.Arguments) (_ *pluginsdk.ToolResult, err error) {
	lease, err := s.borrowSource(ctx, called)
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
	err = lease.Query(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		result, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, called.Ref.Name(), admitted)
		return err
	})
	return result, err
}

// ReachOriginalToolSource fails while the source that took a call cannot answer
// for it.
func (s *ToolResults) ReachOriginalToolSource(ctx context.Context, called tool.Identity) error {
	lease, err := s.borrowSource(ctx, called)
	if err != nil {
		return err
	}
	return lease.Close()
}

func (s *ToolResults) borrowSource(ctx context.Context, called tool.Identity) (*backend.Lease, error) {
	release, installed := plugin.ToolRelease(called)
	if !installed {
		return nil, fmt.Errorf("%w: %s belongs to no plugin", plugin.ErrInvalid, called.Ref)
	}
	return s.backends.BorrowRelease(ctx, release)
}
