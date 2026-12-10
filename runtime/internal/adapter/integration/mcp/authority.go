package mcp

import (
	"context"
	"errors"

	"github.com/Tangerg/flame/runtime/internal/domain/integration/mcpserver"
	"github.com/Tangerg/flame/runtime/internal/domain/run/tool"

	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

type sourceRegistry interface {
	Definition(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
	Dispatchable(context.Context, mcpserver.ID) (mcpserver.Server, bool, error)
}

type authorizedTool struct {
	source Executable
	pool   *Pool
}

func (t authorizedTool) Definition() toolcontract.Definition  { return t.source.Definition() }
func (t authorizedTool) ToolRef() tool.Ref                    { return t.source.ToolRef() }
func (t authorizedTool) MCPSource() mcpserver.Source          { return t.source.MCPSource() }
func (t authorizedTool) SourceFingerprint() framevalue.Digest { return t.source.SourceFingerprint() }
func (t authorizedTool) ServerSummary() string                { return t.source.ServerSummary() }

func (t authorizedTool) ConcurrencyPolicy() func(toolcontract.Invocation) (string, bool) {
	return t.source.ConcurrencyPolicy()
}

func (t authorizedTool) Call(ctx context.Context, invocation toolcontract.Invocation) (toolcontract.Result, error) {
	if err := t.verifySource(ctx); err != nil {
		return toolcontract.Result{}, err
	}
	if !t.pool.inner.admitsUserTool(t.source, invocation) {
		return toolcontract.Result{}, rejected("the captured tool is unavailable from its original connection")
	}
	// Scope binds an input continuation to the executable that issued it.
	return t.source.Tool.Call(ctx, invocation)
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

func (p *Pool) authorizedTools(catalog []Executable) []Tool {
	result := make([]Tool, 0, len(catalog))
	for _, executable := range catalog {
		result = append(result, authorizedTool{source: executable, pool: p})
	}
	return result
}
