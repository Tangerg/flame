package mcp

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/integration/plugin"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"
	"github.com/Tangerg/flame/sdk/go/extension"
	pluginmcp "github.com/Tangerg/flame/sdk/go/plugin/mcp"

	"github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	sdk "github.com/Tangerg/go-sdk/mcp"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type sourceRegistry interface {
	Definition(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
	Dispatchable(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
}

type authorizedTool struct {
	source  Executable
	pool    *Pool
	prepare InstalledToolPreparation
}

func (t authorizedTool) Definition() toolcontract.Definition  { return t.source.Definition() }
func (t authorizedTool) ToolRef() tool.Ref                    { return t.source.ToolRef() }
func (t authorizedTool) MCPSource() mcpserver.Source          { return t.source.MCPSource() }
func (t authorizedTool) SourceFingerprint() framevalue.Digest { return t.source.SourceFingerprint() }
func (t authorizedTool) ServerSummary() string                { return t.source.ServerSummary() }

func (t authorizedTool) InstallationActivation() (plugin.Activation, error) {
	return t.source.InstallationActivation()
}

func (t authorizedTool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	return t.source.ConcurrencyPolicy()
}

func (t authorizedTool) Call(ctx context.Context, invocation toolcontract.Invocation) (_ toolcontract.Result, returned error) {
	installation, managed := t.source.server.ID().Origin().Installation()
	if !managed {
		if err := t.verifySource(ctx); err != nil {
			return toolcontract.Result{}, err
		}
		if !t.pool.inner.admitsUserTool(t.source, invocation) {
			return toolcontract.Result{}, rejected("the captured tool is unavailable from its original connection")
		}
		// Scope binds an input continuation to the executable that issued it.
		return t.source.Tool.Call(ctx, invocation)
	}
	if err := t.admit(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	captured, err := operation.Capture(ctx, framecall.Target{Scope: extension.ScopeInstallation, Reference: installation.String()})
	if err != nil {
		return toolcontract.Result{}, err
	}
	metadata := sdk.ParamsBase{}
	if err := metadata.Set(pluginmcp.InvocationMetadataKey, captured); err != nil {
		return toolcontract.Result{}, err
	}
	t.source = t.source.WithCallMetadata(metadata)
	ctx, err = pluginmcp.WithInvocation(ctx, captured)
	if err != nil {
		return toolcontract.Result{}, err
	}
	call, release, err := t.prepare(ctx, t.source, t.pool.toolHost(t.source))
	if err != nil {
		return toolcontract.Result{}, err
	}
	if release == nil {
		return toolcontract.Result{}, errors.New("mcp: prepared tool call requires release")
	}
	defer func() { returned = errors.Join(returned, release()) }()
	if call == nil {
		return toolcontract.Result{}, errors.New("mcp: prepared tool call is required")
	}
	if err := t.admit(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	return call(invocation)
}

func (t authorizedTool) admit(ctx context.Context) error {
	if err := t.verifySource(ctx); err != nil {
		return err
	}
	if !t.source.Current() {
		return rejected("source connection is no longer current")
	}
	return nil
}

func (t authorizedTool) verifySource(ctx context.Context) error {
	if err := frame.ContextError(ctx); err != nil {
		return err
	}
	current, found, err := t.pool.registry.Dispatchable(ctx, t.source.server.ID())
	if cause := frame.ContextError(ctx); cause != nil {
		return errors.Join(err, cause)
	}
	if err != nil {
		failure, failureErr := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindFailed, Cause: err, Output: toolcontract.NewTextOutput("current source authority could not be verified")})
		if failureErr != nil {
			return failureErr
		}
		return failure
	}
	if !found || !current.Enabled {
		return rejected("source authority is no longer admitted")
	}
	if err := current.Validate(); err != nil {
		failure, failureErr := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindFailed, Cause: err, Output: toolcontract.NewTextOutput("current source configuration could not be verified")})
		if failureErr != nil {
			return failureErr
		}
		return failure
	}
	if !t.source.server.SameConnection(current) {
		return rejected("source configuration is no longer current")
	}
	return nil
}

func rejected(reason string) error {
	failure, err := toolcontract.NewFailure(toolcontract.FailureConfig{Kind: toolcontract.FailureKindRejected, Output: toolcontract.NewTextOutput(reason)})
	if err != nil {
		return err
	}
	return failure
}

func (p *Pool) authorizedTools(catalog []Executable, prepare InstalledToolPreparation) []Tool {
	result := make([]Tool, 0, len(catalog))
	for _, executable := range catalog {
		result = append(result, authorizedTool{source: executable, pool: p, prepare: prepare})
	}
	return result
}

func (t authorizedTool) CallActivation(ctx context.Context, activation plugin.Activation, invocation toolcontract.Invocation) (result toolcontract.Result, err error) {
	borrowed, err := t.pool.BorrowActivation(ctx, t.source.server.ID(), activation)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, borrowed.Close()) }()
	ctx = borrowed.Context()
	_, err = t.pool.SessionActor(ctx, t.source.server.ID(), borrowed.Session())
	if err != nil {
		return result, err
	}
	fingerprint, err := borrowed.SourceFingerprint()
	if err != nil {
		return result, err
	}
	if fingerprint != t.source.server.AuthorityFingerprint() {
		return result, plugin.ErrStale
	}
	tools, err := sourceTools(ctx, nil, t.source.server, borrowed.Session())
	if err != nil {
		return result, err
	}
	for _, candidate := range tools {
		if candidate.reference != t.source.reference {
			continue
		}
		if !t.source.sameDispatchContract(candidate, invocation) {
			return result, plugin.ErrStale
		}
		candidate.held = borrowed
		candidate.owner = t.source.owner
		t.source = candidate
		return t.Call(ctx, invocation)
	}
	return result, ErrUnavailable
}
