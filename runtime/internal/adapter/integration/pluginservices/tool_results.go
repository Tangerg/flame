package pluginservices

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/adapter/integration/backend"
	"github.com/Tangerg/flame/runtime/internal/application/integration/plugins"
	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	sdkbackend "github.com/Tangerg/flame/sdk/go/plugin/backend"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/samber/lo"
)

type ToolResults struct {
	installations plugins.Store
	backends      *backend.Backends
}

func (s *ToolResults) OwnsToolSource(ctx context.Context, ref tool.Ref, release framevalue.Digest, activation plugin.Activation) (bool, error) {
	_, found, err := s.toolSource(ctx, ref, release, activation)
	return found, err
}

func (s *ToolResults) toolSource(ctx context.Context, ref tool.Ref, release framevalue.Digest, activation plugin.Activation) (mcpserver.ID, bool, error) {
	var zero mcpserver.ID
	server, _, found := ref.MCP()
	if !found {
		return zero, false, nil
	}
	installation, managed := server.Origin().Installation()
	if !managed {
		return zero, false, nil
	}
	if _, err := plugins.OriginalActivation([]plugin.Activation{activation}, installation, release, server.Name()); err != nil {
		return zero, false, err
	}
	snapshot, found, err := s.installations.Get(ctx, installation)
	if err != nil || !found {
		return zero, false, err
	}
	if snapshot.Selected.Digest() != release {
		return zero, false, nil
	}
	for _, declared := range snapshot.Selected.Declaration().Servers {
		if !snapshot.Installation.ServerEnabled(declared.Name) {
			continue
		}
		id, err := snapshot.Installation.ServerID(declared.Name)
		if err != nil {
			return zero, false, err
		}
		if id == server {
			return server, true, nil
		}
	}
	return zero, false, nil
}

func (s *ToolResults) OriginalToolResult(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest, activation plugin.Activation, callID string, arguments tool.Arguments) (_ *toolcontract.Output, err error) {
	lease, err := s.originalToolSession(ctx, ref, release, authority, activation)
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
	var output *toolcontract.Output
	err = lease.Call(ctx, sdkbackend.ToolsExport, func(ctx context.Context, tools frame.Service) error {
		var err error
		output, err = pluginsdk.ReadToolReceipt(ctx, tools, callID, remote.String(), admitted)
		return err
	})
	return output, err
}

func (s *ToolResults) AwaitOriginalToolSource(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest, activation plugin.Activation) (bool, error) {
	if err := frame.ContextError(ctx); err != nil {
		return false, err
	}
	borrowed, err := s.originalToolSession(ctx, ref, release, authority, activation)
	if borrowed != nil {
		err = errors.Join(err, borrowed.Close())
	}
	if ctx.Err() == nil && (errors.Is(err, plugin.ErrUnavailable) || errors.Is(err, backend.ErrUnavailable)) {
		return false, nil
	}
	return err == nil, err
}

func (s *ToolResults) originalToolSession(ctx context.Context, ref tool.Ref, release, authority framevalue.Digest, activation plugin.Activation) (*backend.Lease, error) {
	source, found, err := s.toolSource(ctx, ref, release, activation)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, plugin.ErrUnavailable
	}
	lease, err := s.backends.BorrowActivation(ctx, source, activation)
	if err != nil {
		return nil, err
	}
	if lease.Fingerprint() != authority {
		return nil, errors.Join(plugin.ErrStale, lease.Close())
	}
	return lease, nil
}

func NewToolResults(store plugins.Store, backends *backend.Backends) (*ToolResults, error) {
	if lo.IsNil(store) || backends == nil {
		return nil, errors.New("tool results: installation store and backends are required")
	}
	return &ToolResults{installations: store, backends: backends}, nil
}
