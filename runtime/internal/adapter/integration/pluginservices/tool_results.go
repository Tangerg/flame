package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// ToolResults asks the source of an installed Tool how a call to it ended.
type ToolResults struct{ backends *backend.Backends }

func NewToolResults(backends *backend.Backends) (*ToolResults, error) {
	if backends == nil {
		return nil, errors.New("tool results: backends are required")
	}
	return &ToolResults{backends: backends}, nil
}

func (s *ToolResults) OriginalToolResult(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest, callID string, arguments tool.Arguments) (_ *pluginsdk.ToolResult, err error) {
	lease, err := s.originalToolSession(ctx, ref, release, authority)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, lease.Close()) }()
	admitted, err := framevalue.ParseJSON([]byte(arguments.Canonical()))
	if err != nil {
		return nil, err
	}
	installation, _ := lease.Server().Origin().Installation()
	ctx = operation.Bind(ctx, "plugins.tool-receipt", callID)
	invocation, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return nil, err
	}
	if ctx, err = framecall.WithInvocation(ctx, invocation); err != nil {
		return nil, err
	}
	_, remote, _ := ref.MCP()
	var result *pluginsdk.ToolResult
	err = lease.Query(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		result, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, remote.String(), admitted)
		return err
	})
	return result, err
}

// ReachOriginalToolSource fails while the source that took a call cannot answer
// for it.
func (s *ToolResults) ReachOriginalToolSource(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest) error {
	lease, err := s.originalToolSession(ctx, ref, release, authority)
	if err != nil {
		return err
	}
	return lease.Close()
}

func (s *ToolResults) originalToolSession(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest) (*backend.Lease, error) {
	source, _, found := ref.MCP()
	if !found {
		return nil, plugin.ErrInvalid
	}
	lease, err := s.backends.BorrowRelease(ctx, source, release)
	if err != nil {
		return nil, err
	}
	if lease.Fingerprint() != authority {
		return nil, errors.Join(plugin.ErrStale, lease.Close())
	}
	return lease, nil
}
